package telegram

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

	"bellcote/relay/internal/state"
)

// fakeTelegram is an in-memory Telegram Bot API.
type fakeTelegram struct {
	mu       sync.Mutex
	updates  []Update
	sent     []map[string]any
	throttle int // number of sendMessage calls to answer with 429 first
}

func (f *fakeTelegram) push(chat int64, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := Update{UpdateID: int64(len(f.updates) + 1)}
	u.Message = &struct {
		Text string `json:"text"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	}{Text: text}
	u.Message.Chat.ID = chat
	f.updates = append(f.updates, u)
}

func (f *fakeTelegram) messages() []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]any(nil), f.sent...)
}

func (f *fakeTelegram) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var params map[string]any
	json.NewDecoder(r.Body).Decode(&params)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/getUpdates"):
		offset := int64(params["offset"].(float64))
		var out []Update
		for _, u := range f.updates {
			if u.UpdateID >= offset {
				out = append(out, u)
			}
		}
		res, _ := json.Marshal(out)
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": json.RawMessage(res)})
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		if f.throttle > 0 {
			f.throttle--
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 429, "description": "Too Many Requests", "parameters": map[string]any{"retry_after": 0}})
			return
		}
		f.sent = append(f.sent, params)
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{}})
	default:
		http.NotFound(w, r)
	}
}

func newBot(t *testing.T, fake *fakeTelegram) (*Bot, *state.Store, func()) {
	t.Helper()
	srv := httptest.NewServer(fake)
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	api := &Client{BaseURL: srv.URL + "/botTEST", HTTP: srv.Client()}
	b := New(api, Config{
		RealmURL: "https://onyx.testnets.gno.land/r/g1demo/bell/v0",
		PkgPath:  "gno.land/r/g1demo/bell/v0",
		ChainID:  "onyx-1",
		RPC:      "https://rpc.onyx.testnets.gno.land:443",
	}, st)
	b.globalGap, b.chatGap = 0, 0
	return b, st, srv.Close
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

var hashRe = regexp.MustCompile(`\n([0-9a-f]{64})\n`)

func TestStartHandsOutALinkCode(t *testing.T) {
	fake := &fakeTelegram{}
	b, st, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)

	fake.push(42, "/start")
	waitFor(t, func() bool { return len(fake.messages()) == 1 })

	text := fake.messages()[0]["text"].(string)
	m := hashRe.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no code hash in reply: %q", text)
	}
	hash := m[1]
	if !strings.Contains(text, "https://onyx.testnets.gno.land/r/g1demo/bell/v0$help&func=LinkChannel&codeHash="+hash) {
		t.Errorf("reply should carry a pre-filled gnoweb call link: %q", text)
	}
	if !strings.Contains(text, "-func LinkChannel -args "+hash) {
		t.Errorf("reply should carry a gnokey command: %q", text)
	}
	if fake.messages()[0]["disable_web_page_preview"] != true {
		t.Error("link previews should be off")
	}
	if tgt, ok := st.TakePending(hash, time.Now()); !ok || tgt != "tg:42" {
		t.Error("the code should be pending for chat 42")
	}
}

func TestStatusWatchesAndStop(t *testing.T) {
	fake := &fakeTelegram{}
	b, st, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)

	fake.push(7, "/status")
	waitFor(t, func() bool { return len(fake.messages()) == 1 })
	if !strings.Contains(fake.messages()[0]["text"].(string), "isn't linked") {
		t.Errorf("unlinked status: %q", fake.messages()[0]["text"])
	}

	st.Link("tg:7", "g1alice")
	st.PutWatch(state.Watch{ID: 3, Owner: "g1alice", PkgPath: "gno.land/r/x/quests", EventType: "Claimed", AttrKey: "poster"})
	fake.push(7, "/status@BellcoteBot")
	fake.push(7, "/watches")
	fake.push(7, "/stop")
	waitFor(t, func() bool { return len(fake.messages()) == 4 })

	msgs := fake.messages()
	if !strings.Contains(msgs[1]["text"].(string), "Linked to g1alice") || !strings.Contains(msgs[1]["text"].(string), "Watches: 1") {
		t.Errorf("status: %q", msgs[1]["text"])
	}
	if !strings.Contains(msgs[2]["text"].(string), "#3 gno.land/r/x/quests: Claimed where poster is you") {
		t.Errorf("watches: %q", msgs[2]["text"])
	}
	if !strings.Contains(msgs[3]["text"].(string), "Stopped") {
		t.Errorf("stop: %q", msgs[3]["text"])
	}
	if _, ok := st.AddressOf("tg:7"); ok {
		t.Error("/stop should unlink the chat")
	}
}

func TestOutboxRetriesWhenThrottled(t *testing.T) {
	fake := &fakeTelegram{throttle: 2}
	b, _, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.drain(ctx)

	b.Send("tg:9", "🔔 Your quest #12 was claimed")
	b.Send("dc:9", "not for Telegram") // ignored: wrong platform
	waitFor(t, func() bool { return len(fake.messages()) == 1 })
	if fake.messages()[0]["text"] != "🔔 Your quest #12 was claimed" {
		t.Errorf("text = %q", fake.messages()[0]["text"])
	}
}
