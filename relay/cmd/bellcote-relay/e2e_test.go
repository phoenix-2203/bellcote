package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/indexer"
	"bellcote/relay/internal/state"
)

const (
	e2eBell  = "gno.land/r/g1demo/bell/v0"
	e2eQuest = "gno.land/r/acme/quests"
	e2eAlice = "g1v9kxjcm9ta047h6lta047h6lta047h6l43dz7h"
)

// fakeChain is an indexer: HTTP queries over stored txs, plus a websocket
// that pushes whatever the test sends on live. Closing a connection is done
// by sending on drop.
type fakeChain struct {
	mu   sync.Mutex
	txs  []indexer.Tx
	head int64
	live chan indexer.Tx
	drop chan struct{}
	subs int
}

func (c *fakeChain) add(tx indexer.Tx) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.txs = append(c.txs, tx)
	if tx.Height > c.head {
		c.head = tx.Height
	}
}

func (c *fakeChain) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Upgrade") == "websocket" {
		c.serveWS(w, r)
		return
	}
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	json.NewDecoder(r.Body).Decode(&req)
	c.mu.Lock()
	defer c.mu.Unlock()
	if strings.Contains(req.Query, "latestBlockHeight") {
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"latestBlockHeight": c.head}})
		return
	}
	gt, lt := int64(req.Variables["from"].(float64)), int64(req.Variables["to"].(float64))
	out := []indexer.Tx{}
	for _, tx := range c.txs {
		if tx.Height > gt && tx.Height < lt {
			out = append(out, tx)
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"getTransactions": out}})
}

func (c *fakeChain) serveWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"graphql-transport-ws"}})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ctx := r.Context()
	conn.Read(ctx) // connection_init
	conn.Write(ctx, websocket.MessageText, []byte(`{"type":"connection_ack"}`))
	conn.Read(ctx) // subscribe
	c.mu.Lock()
	c.subs++
	c.mu.Unlock()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.drop:
			return
		case tx := <-c.live:
			c.add(tx)
			payload, _ := json.Marshal(map[string]any{"data": map[string]any{"getTransactions": tx}})
			msg, _ := json.Marshal(map[string]any{"id": "bellcote", "type": "next", "payload": json.RawMessage(payload)})
			conn.Write(ctx, websocket.MessageText, msg)
		}
	}
}

func (c *fakeChain) subscriptions() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.subs
}

// fakeBot is a Telegram Bot API that records sent messages.
type fakeBot struct {
	mu      sync.Mutex
	updates []map[string]any
	sent    []string
}

func (b *fakeBot) say(chat int64, text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.updates = append(b.updates, map[string]any{
		"update_id": len(b.updates) + 1,
		"message":   map[string]any{"text": text, "chat": map[string]any{"id": chat}},
	})
}

func (b *fakeBot) messages() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.sent...)
}

func (b *fakeBot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var p map[string]any
	json.NewDecoder(r.Body).Decode(&p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if strings.HasSuffix(r.URL.Path, "/sendMessage") {
		kb, _ := json.Marshal(p["reply_markup"])
		b.sent = append(b.sent, p["text"].(string)+"\n"+string(kb))
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{}})
		return
	}
	// getUpdates: return pending updates at once, otherwise a short empty poll.
	offset := int(p["offset"].(float64))
	var out []map[string]any
	for _, u := range b.updates {
		if u["update_id"].(int) >= offset {
			out = append(out, u)
		}
	}
	if len(out) == 0 {
		b.mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		b.mu.Lock()
	}
	json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": out})
}

func gnoTx(hash string, height int64, pkg, typ string, kv ...string) indexer.Tx {
	ev := indexer.Event{Typename: "GnoEvent", Type: typ, PkgPath: pkg}
	for i := 0; i+1 < len(kv); i += 2 {
		ev.Attrs = append(ev.Attrs, indexer.Attr{Key: kv[i], Value: kv[i+1]})
	}
	tx := indexer.Tx{Hash: hash, Height: height}
	tx.Response.Events = []indexer.Event{ev}
	return tx
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestEndToEnd(t *testing.T) {
	chain := &fakeChain{head: 100, live: make(chan indexer.Tx), drop: make(chan struct{})}
	idx := httptest.NewServer(chain)
	defer idx.Close()
	tg := &fakeBot{}
	tgSrv := httptest.NewServer(tg)
	defer tgSrv.Close()

	cfg, err := loadConfig(func(k string) string {
		return map[string]string{
			"BELLCOTE_PKG":   e2eBell,
			"TELEGRAM_TOKEN": "TEST",
			"TELEGRAM_API":   tgSrv.URL,
			"INDEXER_HTTP":   idx.URL,
			"INDEXER_WS":     "ws" + strings.TrimPrefix(idx.URL, "http"),
			"STATE_FILE":     filepath.Join(t.TempDir(), "state.json"),
			"START_HEIGHT":   "100",
		}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg) }()

	eventually(t, "the live stream", func() bool { return chain.subscriptions() == 1 })

	// 1. A user asks the bot to link this chat. (/link skips the sample
	// alert that /start sends first; the telegram tests cover that.)
	tg.say(42, "/link")
	eventually(t, "a link code", func() bool { return len(tg.messages()) == 1 })
	code := regexp.MustCompile(`cmd:term:([0-9a-f]{32})`).FindStringSubmatch(tg.messages()[0])[1]
	hash := state.LinkHash(code, e2eAlice)

	// 2. Their LinkChannel transaction lands on chain.
	chain.live <- gnoTx("t101", 101, e2eBell, "ChannelLinkRequested", "user", e2eAlice, "code_hash", hash)
	eventually(t, "link confirmation", func() bool { return len(tg.messages()) == 2 })
	if !strings.Contains(tg.messages()[1], "<b>Chat linked</b>") || !strings.Contains(tg.messages()[1], "<code>"+e2eAlice+"</code>") {
		t.Fatalf("confirmation = %q", tg.messages()[1])
	}

	// 3. They watch a realm that has no Bellcote integration, and it fires.
	chain.live <- gnoTx("t102", 102, e2eBell, "WatchAdded", "id", "1", "owner", e2eAlice, "pkg_path", e2eQuest, "event_type", "Approved", "attr_key", "recipient")
	chain.live <- gnoTx("t103", 103, e2eQuest, "Approved", "quest", "12", "recipient", "g1someoneelse")
	chain.live <- gnoTx("t105", 105, e2eQuest, "Approved", "quest", "12", "recipient", e2eAlice)
	eventually(t, "watch alert", func() bool { return len(tg.messages()) == 3 })
	if !strings.Contains(tg.messages()[2], "<b>acme/quests · Approved</b>") || !strings.Contains(tg.messages()[2], "Sent to you.") {
		t.Fatalf("watch alert = %q", tg.messages()[2])
	}

	// 4. An integrated realm sends a notice.
	chain.live <- gnoTx("t106", 106, e2eBell, "Notice", "id", "1", "to", e2eAlice, "from", e2eQuest, "kind", "claim", "title", "Your quest #12 was claimed", "link", "/r/acme/quests:12")
	eventually(t, "notice", func() bool { return len(tg.messages()) == 4 })

	// 5. The stream drops; a notice lands while the relay is disconnected.
	chain.drop <- struct{}{}
	chain.add(gnoTx("t107", 107, e2eBell, "Notice", "id", "2", "to", e2eAlice, "from", e2eQuest, "kind", "approved", "title", "Your work on quest #12 was approved", "link", ""))
	eventually(t, "reconnect", func() bool { return chain.subscriptions() == 2 })
	eventually(t, "missed notice after reconnect", func() bool { return len(tg.messages()) == 5 })
	time.Sleep(300 * time.Millisecond)

	msgs := tg.messages()
	if len(msgs) != 5 {
		t.Fatalf("want exactly 5 messages (no duplicates after reconnect), got %d:\n%s", len(msgs), strings.Join(msgs, "\n---\n"))
	}
	if !strings.Contains(msgs[3], "Your quest #12 was claimed") || !strings.Contains(msgs[4], "was approved") {
		t.Fatalf("unexpected notices:\n%s\n---\n%s", msgs[3], msgs[4])
	}

	// 6. The in-chat inbox shows what arrived, newest first, without a browser.
	tg.say(42, "/inbox")
	eventually(t, "inbox", func() bool { return len(tg.messages()) == 6 })
	inbox := tg.messages()[5]
	for _, want := range []string{"Your inbox", "2 unread", "Your work on quest #12 was approved", "Your quest #12 was claimed", "Approved"} {
		if !strings.Contains(inbox, want) {
			t.Fatalf("inbox should contain %q:\n%s", want, inbox)
		}
	}
	if strings.Index(inbox, "approved</b>") > strings.Index(inbox, "claimed</b>") {
		t.Fatalf("inbox should be newest first:\n%s", inbox)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("relay did not stop")
	}
}

func TestConfigRequiresRealmPath(t *testing.T) {
	if _, err := loadConfig(func(string) string { return "" }); err == nil {
		t.Fatal("missing BELLCOTE_PKG should be an error")
	}
}

type capture struct{ got []string }

func (c *capture) Send(target string, m alert.Message) { c.got = append(c.got, target+" "+m.Title) }

func TestRouterSendsByPlatform(t *testing.T) {
	tg, dc := &capture{}, &capture{}
	r := router{"tg": tg, "dc": dc}
	r.Send("tg:1", alert.Message{Title: "a"})
	r.Send("dc:2", alert.Message{Title: "b"})
	r.Send("xx:3", alert.Message{Title: "c"}) // no bot for this platform: dropped
	if len(tg.got) != 1 || tg.got[0] != "tg:1 a" || len(dc.got) != 1 || dc.got[0] != "dc:2 b" {
		t.Fatalf("tg=%v dc=%v", tg.got, dc.got)
	}
}
