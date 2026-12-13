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

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/state"
)

// fakeTelegram is an in-memory Telegram Bot API.
type fakeTelegram struct {
	mu       sync.Mutex
	updates  []Update
	sent     []map[string]any
	edits    []map[string]any
	answers  []map[string]any
	commands any
	throttle int // number of sendMessage calls to answer with 429 first
}

func (f *fakeTelegram) push(chat int64, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, Update{UpdateID: int64(len(f.updates) + 1), Message: &Message{Text: text, Chat: Chat{ID: chat}}})
}

func (f *fakeTelegram) press(chat int64, data string, kb *Keyboard) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, Update{UpdateID: int64(len(f.updates) + 1), CallbackQuery: &CallbackQuery{
		ID: "q1", Data: data, Message: &Message{MessageID: 77, Chat: Chat{ID: chat}, ReplyMarkup: kb},
	}})
}

func (f *fakeTelegram) counts() (edits, answers int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.edits), len(f.answers)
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
	case strings.HasSuffix(r.URL.Path, "/editMessageReplyMarkup"):
		f.edits = append(f.edits, params)
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
	case strings.HasSuffix(r.URL.Path, "/setMyCommands"):
		f.commands = params["commands"]
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
	case strings.HasSuffix(r.URL.Path, "/answerCallbackQuery"):
		f.answers = append(f.answers, params)
		json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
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

var termRe = regexp.MustCompile(`cmd:term:([0-9a-f]{32})`)

var codeRe = regexp.MustCompile(`'([0-9a-f]{32}):YOURADDRESS'`)

func TestStartHandsOutALinkCode(t *testing.T) {
	fake := &fakeTelegram{}
	b, st, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)

	fake.push(42, "/start")
	waitFor(t, func() bool { return len(fake.messages()) == 2 })

	// A first-timer gets a sample alert before anything else.
	if first := fake.messages()[0]["text"].(string); !strings.Contains(first, "sample") || !strings.Contains(first, "You were challenged") {
		t.Fatalf("first reply should be the sample alert: %q", first)
	}
	text := fake.messages()[1]["text"].(string)
	kb, _ := json.Marshal(fake.messages()[1]["reply_markup"])
	m := termRe.FindStringSubmatch(string(kb))
	if m == nil {
		t.Fatalf("no Use the terminal button with a code: %s", kb)
	}
	hash := m[1]
	if !strings.Contains(string(kb), `"url":"https://onyx.testnets.gno.land/r/g1demo/bell/v0$help\u0026func=LinkChannel"`) || strings.Count(string(kb), hash) != 1 {
		t.Errorf("without a signing page the button opens gnoweb's form, and the secret code never goes in a URL a server sees: %s", kb)
	}
	if fake.messages()[1]["parse_mode"] != "HTML" || !strings.Contains(text, "<b>Link this chat to your wallet</b>") || strings.Contains(text, "gnokey") {
		t.Errorf("reply should be short formatted HTML: %q", text)
	}
	// Tapping Use the terminal sends the command.
	fake.press(42, "cmd:term:"+hash, nil)
	waitFor(t, func() bool { return len(fake.messages()) == 3 })
	if cmd := fake.messages()[2]["text"].(string); !strings.Contains(cmd, "-func LinkChannel") || !strings.Contains(cmd, hash+":YOURADDRESS") {
		t.Errorf("terminal reply = %q", cmd)
	}
	if lp, _ := fake.messages()[0]["link_preview_options"].(map[string]any); lp["is_disabled"] != true {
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
	if !strings.Contains(msgs[1]["text"].(string), "<code>g1alice</code>") || !strings.Contains(msgs[1]["text"].(string), "<b>Watches</b>  1") {
		t.Errorf("status: %q", msgs[1]["text"])
	}
	if !strings.Contains(msgs[2]["text"].(string), "<b>#3 · x/quests</b>  Claimed, when you're the poster") {
		t.Errorf("watches: %q", msgs[2]["text"])
	}
	if !strings.Contains(msgs[3]["text"].(string), "Alerts stopped") {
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

	b.Send("tg:9", alert.Message{Title: "Your quest #12 was claimed <now>"})
	b.Send("dc:9", alert.Message{Title: "not for Telegram"}) // ignored: wrong platform
	waitFor(t, func() bool { return len(fake.messages()) == 1 })
	if got := fake.messages()[0]["text"]; got != "🔔 <b>Your quest #12 was claimed &lt;now&gt;</b>" {
		t.Errorf("text = %q", got)
	}
}

func TestMuteAsksHowLongThenSilences(t *testing.T) {
	fake := &fakeTelegram{}
	b, st, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)

	pkg := "gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3"
	key := alert.KeyFor(pkg)
	st.RememberSource(key, pkg)
	_, kb := Render(alert.Message{Title: "Challenge created", Buttons: []alert.Button{{Label: "Open tengen/v3", URL: "https://x"}}, MuteKey: key, MuteName: "tengen/v3"})
	lastRow := kb.Rows[len(kb.Rows)-1]
	if last := lastRow[len(lastRow)-1]; last.CallbackData != "mute:"+key || last.Text != "🔕 Mute tengen/v3" {
		t.Fatalf("mute button = %+v", last)
	}

	// 1. Mute asks how long, and keeps the other buttons.
	fake.press(5, "mute:"+key, kb)
	waitFor(t, func() bool { e, a := fake.counts(); return e == 1 && a == 1 })
	if st.IsMuted("tg:5", key, time.Now()) {
		t.Fatal("pressing mute should only ask how long")
	}
	var asked Keyboard
	fake.mu.Lock()
	raw, _ := json.Marshal(fake.edits[0]["reply_markup"])
	fake.mu.Unlock()
	json.Unmarshal(raw, &asked)
	if !strings.Contains(string(raw), "Open tengen/v3") || !strings.Contains(string(raw), `"mf:`+key+`:1d"`) || !strings.Contains(string(raw), `"mc:`+key+`"`) {
		t.Fatalf("picker = %s", raw)
	}

	// 2. Choosing a day mutes for a day and flips to Unmute.
	fake.press(5, "mf:"+key+":1d", &asked)
	waitFor(t, func() bool { e, a := fake.counts(); return e == 2 && a == 2 })
	if !st.IsMuted("tg:5", key, time.Now().Add(23*time.Hour)) || st.IsMuted("tg:5", key, time.Now().Add(25*time.Hour)) {
		t.Fatal("a day's mute should last a day")
	}
	fake.mu.Lock()
	raw, _ = json.Marshal(fake.edits[1]["reply_markup"])
	toast := fake.answers[1]["text"]
	fake.mu.Unlock()
	if !strings.Contains(string(raw), "unmute:"+key) || strings.Contains(string(raw), "mf:") || !strings.Contains(string(raw), "muted 1 day") {
		t.Errorf("after choosing: %s", raw)
	}
	if toast != "Muted tengen/v3 in this chat for 1 day." {
		t.Errorf("toast = %q", toast)
	}

	fake.push(5, "/unmute")
	waitFor(t, func() bool { return len(fake.messages()) == 1 })
	if st.IsMuted("tg:5", key, time.Now()) {
		t.Error("/unmute should lift the mute")
	}
}

func TestRegistersCommandMenu(t *testing.T) {
	fake := &fakeTelegram{}
	b, _, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)
	waitFor(t, func() bool { fake.mu.Lock(); defer fake.mu.Unlock(); return fake.commands != nil })
	fake.mu.Lock()
	raw, _ := json.Marshal(fake.commands)
	fake.mu.Unlock()
	if !strings.Contains(string(raw), `"command":"start"`) || !strings.Contains(string(raw), `"command":"unmute"`) {
		t.Errorf("menu = %s", raw)
	}
}

func TestRenderEscapesAndLaysOut(t *testing.T) {
	html, kb := Render(alert.Message{
		Title:   "a <b> & c",
		Context: "ctx",
		Fields:  []alert.Field{{Name: "Creator", Value: "g1xh3nh…8d6al", Code: true}},
		Buttons: []alert.Button{{Label: "A", URL: "https://a"}, {Label: "B", URL: "https://b"}, {Label: "C", URL: "https://c"}},
		Footer:  "Onyx · block 1",
	})
	want := "🔔 <b>a &lt;b&gt; &amp; c</b>\nctx\n\n<b>Creator</b>  <code>g1xh3nh…8d6al</code>\n\n<i>Onyx · block 1</i>"
	if html != want {
		t.Errorf("html =\n%s\nwant\n%s", html, want)
	}
	if len(kb.Rows) != 2 || len(kb.Rows[0]) != 2 || len(kb.Rows[1]) != 1 {
		t.Errorf("buttons should go two to a row: %+v", kb.Rows)
	}
}

func TestCommandButtons(t *testing.T) {
	fake := &fakeTelegram{}
	b, st, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)

	fake.push(8, "/help")
	waitFor(t, func() bool { return len(fake.messages()) == 1 })
	kb, _ := json.Marshal(fake.messages()[0]["reply_markup"])
	if !strings.Contains(string(kb), `"callback_data":"cmd:link"`) {
		t.Fatalf("an unlinked chat's help should offer a Link button: %s", kb)
	}

	st.Link("tg:8", "g1alice")
	fake.press(8, "cmd:status", nil)
	waitFor(t, func() bool { return len(fake.messages()) == 2 })
	text := fake.messages()[1]["text"].(string)
	kb, _ = json.Marshal(fake.messages()[1]["reply_markup"])
	if !strings.Contains(text, "<b>Linked</b>") || !strings.Contains(string(kb), `"cmd:watches"`) || !strings.Contains(string(kb), `"cmd:stop"`) {
		t.Errorf("status from a button: %q %s", text, kb)
	}
}

func TestInboxAndWatchCommands(t *testing.T) {
	fake := &fakeTelegram{}
	b, st, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)

	fake.push(3, "/inbox")
	waitFor(t, func() bool { return len(fake.messages()) == 1 })
	if !strings.Contains(fake.messages()[0]["text"].(string), "isn&#39;t linked") && !strings.Contains(fake.messages()[0]["text"].(string), "isn't linked") {
		t.Fatalf("unlinked /inbox: %q", fake.messages()[0]["text"])
	}

	st.Link("tg:3", "g1alice")
	st.AddRecent("g1alice", state.Recent{Key: "k", Kind: "notice", NoticeID: 2, Title: "Quest <claimed>", Context: "From questdemo/v1", Time: time.Now()})
	fake.push(3, "/inbox")
	fake.press(3, "cmd:watch", nil)
	waitFor(t, func() bool { return len(fake.messages()) == 3 })
	inbox := fake.messages()[1]["text"].(string)
	if !strings.Contains(inbox, "<b>● Quest &lt;claimed&gt;</b>") || !strings.Contains(inbox, "1 unread") {
		t.Errorf("inbox = %q", inbox)
	}
	watch := fake.messages()[2]["text"].(string)
	if !strings.Contains(watch, "<b>Watch an app</b>") || !strings.Contains(watch, "Tengen challenges") {
		t.Errorf("watch = %q", watch)
	}
	kb, _ := json.Marshal(fake.messages()[2]["reply_markup"])
	if !strings.Contains(string(kb), "func=AddWatch") || !strings.Contains(string(kb), `"cmd:inbox"`) {
		t.Errorf("watch buttons = %s", kb)
	}
}

func TestDescriptionsFitTelegramLimits(t *testing.T) {
	for _, chain := range []string{"onyx-1", "gnoland-1"} {
		if n := len([]rune(Description(chain))); n > 512 {
			t.Errorf("%s description is %d characters, limit 512", chain, n)
		}
	}
	if !strings.Contains(Description("gnoland-1"), "mainnet") || !strings.Contains(Description("onyx-1"), "Onyx testnet") {
		t.Errorf("descriptions should name the network: %q / %q", Description("gnoland-1"), Description("onyx-1"))
	}
	if n := 0; n > 512 {
		t.Errorf("description is %d characters, limit 512", n)
	}
	if n := len([]rune(ShortDescription)); n > 120 {
		t.Errorf("short description is %d characters, limit 120", n)
	}
}

func TestWebhookCommandInTelegram(t *testing.T) {
	fake := &fakeTelegram{}
	b, st, stop := newBot(t, fake)
	defer stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Run(ctx)
	st.Link("tg:42", "g1abc")
	fake.push(42, "/webhook   https://hooks.slack.com/services/T/B/x  ")
	waitFor(t, func() bool { return len(fake.messages()) == 1 })
	if txt := fake.messages()[0]["text"].(string); !strings.Contains(txt, "Webhook on") {
		t.Errorf("reply: %q", txt)
	}
	if st.Webhook("tg:42") != "https://hooks.slack.com/services/T/B/x" {
		t.Errorf("stored %q", st.Webhook("tg:42"))
	}
}

func TestBusyChatDoesNotHoldUpOthers(t *testing.T) {
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	b := New(&Client{}, Config{}, st)
	b.perChat = 5
	now := time.Unix(1000, 0)
	b.now = func() time.Time { return now }
	for i := 0; i < 8; i++ { // a flood in chat 1: only 5 are kept
		b.Send("tg:1", alert.Message{Title: "flood"})
	}
	b.Send("tg:2", alert.Message{Title: "hello"})
	if b.total != 6 {
		t.Fatalf("waiting = %d, want 6 (5 from the flood, 1 for chat 2)", b.total)
	}
	var order []int64
	for i := 0; i < 6; i++ {
		m, wait, ok := b.next()
		for ok && wait > 0 { // a second passes for chat 1
			now = now.Add(wait)
			m, wait, ok = b.next()
		}
		if !ok {
			t.Fatal("ran out early")
		}
		order = append(order, m.chat)
		b.lastChat[m.chat] = now
	}
	if order[1] != 2 {
		t.Errorf("chat 2 should go second, not wait behind the flood: %v", order)
	}
	if _, _, ok := b.next(); ok {
		t.Error("queue should be empty")
	}
}
