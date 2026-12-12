package webhook

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bellcote/relay/internal/alert"
)

func TestCheck(t *testing.T) {
	ok := map[string]Kind{
		"https://hooks.slack.com/services/T0/B0/xyz":    Slack,
		"https://discord.com/api/webhooks/123/abc":      Discord,
		"https://example.com/bellcote":                  JSON,
		"  https://api.example.org:443/hooks/gno?k=1  ": JSON,
		"https://discord.com/channels/1/2":              JSON, // not a webhook path
		"https://8.8.8.8/hook":                          JSON,
	}
	for in, want := range ok {
		if _, k, err := Check(in); err != nil || k != want {
			t.Errorf("Check(%q) = %v, %v; want %v", in, k, err, want)
		}
	}
	for _, bad := range []string{
		"", "http://example.com/x", "ftp://example.com", "https://", "https://user:pw@example.com/x",
		"https://localhost/x", "https://127.0.0.1/x", "https://10.0.0.5/x", "https://192.168.1.1/x",
		"https://169.254.169.254/latest/meta-data", "https://[::1]/x", "https://100.64.0.1/x",
		"https://intranet/x", "https://db.internal/x", "https://printer.local/x", "https://example.com:8080/x",
		"https://example.com/" + strings.Repeat("a", 600), "javascript:alert(1)",
	} {
		if _, _, err := Check(bad); err == nil {
			t.Errorf("Check(%q) should refuse", bad)
		}
	}
}

func sample() alert.Message {
	return alert.Message{Icon: "💸", Title: "wugnot · Payment received", Context: "From g1xh3n…8d6al.",
		Fields:  []alert.Field{{Name: "Amount", Value: "0.001 GNOT"}, {Name: "Block", Value: "1,789,035"}},
		Buttons: []alert.Button{{Label: "Open wugnot", URL: "https://onyx.testnets.gno.land/r/gnoland/wugnot"}}}
}

func TestPayloads(t *testing.T) {
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	addr := "g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5"

	b, _ := Payload(JSON, addr, "Gno.land Onyx", sample(), now)
	var j map[string]any
	json.Unmarshal(b, &j)
	if j["source"] != "bellcote" || j["address"] != addr || j["title"] != "💸 wugnot · Payment received" || j["sent_at"] != "2026-12-12T15:00:00Z" {
		t.Errorf("json payload: %s", b)
	}
	if fs := j["fields"].([]any); len(fs) != 2 || fs[0].(map[string]any)["value"] != "0.001 GNOT" {
		t.Errorf("json fields: %s", b)
	}

	b, _ = Payload(Slack, addr, "Gno.land Onyx", alert.Message{Title: "a <b> & c", Buttons: sample().Buttons}, now)
	var sl map[string]string
	json.Unmarshal(b, &sl)
	if !strings.HasPrefix(sl["text"], "*a &lt;b&gt; &amp; c*") || !strings.Contains(sl["text"], "<https://onyx.testnets.gno.land/r/gnoland/wugnot|Open wugnot>") {
		t.Errorf("slack payload: %q", sl["text"])
	}

	b, _ = Payload(Discord, addr, "Gno.land Onyx", sample(), now)
	s := string(b)
	if !strings.Contains(s, `"username":"Bellcote"`) || !strings.Contains(s, `"parse":[]`) || !strings.Contains(s, "0.001 GNOT") || !strings.Contains(s, "[Open wugnot](") {
		t.Errorf("discord payload: %s", s)
	}
}

type chat struct {
	mu   sync.Mutex
	sent []string
}

func (c *chat) Send(target string, m alert.Message) {
	c.mu.Lock()
	c.sent = append(c.sent, target)
	c.mu.Unlock()
}

func TestSenderPostsAfterTheChat(t *testing.T) {
	var mu sync.Mutex
	var got []map[string]any
	calls := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 { // the first try fails, the retry lands
			w.WriteHeader(502)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var j map[string]any
		json.Unmarshal(body, &j)
		got = append(got, j)
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content type %q", r.Header.Get("Content-Type"))
		}
	}))
	defer srv.Close()

	c := &chat{}
	hooks := map[string]string{"tg:1": srv.URL + "/hook"}
	s := NewSender(c, func(t string) string { return hooks[t] }, func(string) (string, bool) { return "g1abc", true }, "Gno.land Onyx")
	s.Client = srv.Client() // the test server is on 127.0.0.1, which real deliveries refuse

	s.Send("tg:1", sample())
	s.Send("tg:2", sample()) // no webhook: chat only
	if err := s.Deliver(context.Background(), srv.URL+"/hook", "g1abc", sample()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * time.Second)
	mu.Lock()
	defer mu.Unlock()
	if len(c.sent) != 2 {
		t.Errorf("both alerts go to their chats: %v", c.sent)
	}
	if len(got) != 2 || got[0]["address"] != "g1abc" {
		t.Errorf("webhook got %d posts: %v", len(got), got)
	}
}

func TestRealClientRefusesPrivateAddresses(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("a private address was reached") }))
	defer srv.Close()
	s := NewSender(&chat{}, func(string) string { return "" }, func(string) (string, bool) { return "", false }, "x")
	err := s.Deliver(context.Background(), srv.URL+"/hook", "g1", sample())
	if err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("want a refusal, got %v", err)
	}
}
