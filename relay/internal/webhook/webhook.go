// Package webhook also delivers each alert to a URL a chat registered:
// a Slack or Discord incoming webhook, or any HTTPS endpoint that takes JSON,
// such as a team's own backend or an automation tool.
package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"bellcote/relay/internal/alert"
)

// MaxURLLen keeps stored URLs reasonable.
const MaxURLLen = 500

// Kind is the format a URL gets.
type Kind string

const (
	Slack   Kind = "slack"
	Discord Kind = "discord"
	JSON    Kind = "json"
)

// Check accepts only HTTPS URLs on public hosts, with no user info, and says
// which format the URL gets. The address it resolves to is checked again
// on every delivery, so a name that later points inside a network is refused.
func Check(raw string) (string, Kind, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > MaxURLLen {
		return "", "", errors.New("send an https:// URL, up to 500 characters")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", "", errors.New("that isn't an https:// URL")
	}
	if p := u.Port(); p != "" && p != "443" {
		return "", "", errors.New("use the standard HTTPS port")
	}
	host := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(host); ip != nil {
		if !public(ip) {
			return "", "", errors.New("that address isn't on the public internet")
		}
	} else if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".local") || !strings.Contains(host, ".") {
		return "", "", errors.New("that host isn't on the public internet")
	}
	return u.String(), KindOf(u), nil
}

// KindOf picks the payload format from the host.
func KindOf(u *url.URL) Kind {
	h := strings.ToLower(u.Hostname())
	switch {
	case h == "hooks.slack.com":
		return Slack
	case (h == "discord.com" || h == "discordapp.com" || strings.HasSuffix(h, ".discord.com")) && strings.HasPrefix(u.Path, "/api/webhooks/"):
		return Discord
	}
	return JSON
}

// Masked shows a URL without its secret path: "hooks.slack.com/…".
func Masked(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "a URL"
	}
	return u.Hostname() + "/…"
}

func public(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() || ip.IsMulticast() ||
		(ip.To4() != nil && ip.To4()[0] == 100 && ip.To4()[1]&0xc0 == 64)) // 100.64.0.0/10, carrier NAT
}

// Payload builds the body for a URL of the given kind.
func Payload(kind Kind, address, network string, m alert.Message, now time.Time) ([]byte, error) {
	title := m.Title
	if icon := m.Icon; icon != "" {
		title = icon + " " + title
	}
	switch kind {
	case Slack:
		var b strings.Builder
		b.WriteString("*" + slackEscape(title) + "*")
		if m.Context != "" {
			b.WriteString("\n" + slackEscape(m.Context))
		}
		if m.Body != "" {
			b.WriteString("\n" + slackEscape(m.Body))
		}
		for _, f := range m.Fields {
			b.WriteString("\n*" + slackEscape(f.Name) + ":* " + slackEscape(f.Value))
		}
		var links []string
		for _, bt := range m.Buttons {
			links = append(links, "<"+bt.URL+"|"+slackEscape(bt.Label)+">")
		}
		if len(links) > 0 {
			b.WriteString("\n" + strings.Join(links, " · "))
		}
		return json.Marshal(map[string]any{"text": b.String()})
	case Discord:
		embed := map[string]any{"title": trim(title, 256), "color": 0x2E8B6E, "timestamp": now.UTC().Format(time.RFC3339)}
		desc := m.Context
		if m.Body != "" {
			desc = strings.TrimSpace(desc + "\n" + m.Body)
		}
		var links []string
		for _, bt := range m.Buttons {
			links = append(links, "["+bt.Label+"]("+bt.URL+")")
		}
		if len(links) > 0 {
			desc = strings.TrimSpace(desc + "\n" + strings.Join(links, " · "))
		}
		if desc != "" {
			embed["description"] = trim(desc, 4000)
		}
		var fs []map[string]any
		for _, f := range m.Fields {
			fs = append(fs, map[string]any{"name": trim(f.Name, 256), "value": trim(f.Value, 1024), "inline": true})
		}
		if len(fs) > 0 {
			embed["fields"] = fs
		}
		embed["footer"] = map[string]string{"text": "Bellcote · " + network}
		return json.Marshal(map[string]any{"username": "Bellcote", "allowed_mentions": map[string]any{"parse": []string{}}, "embeds": []any{embed}})
	}
	type field struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	type link struct {
		Label string `json:"label"`
		URL   string `json:"url"`
	}
	out := struct {
		Source  string  `json:"source"`
		Network string  `json:"network"`
		Address string  `json:"address"`
		Title   string  `json:"title"`
		Context string  `json:"context,omitempty"`
		Body    string  `json:"body,omitempty"`
		Fields  []field `json:"fields,omitempty"`
		Links   []link  `json:"links,omitempty"`
		SentAt  string  `json:"sent_at"`
	}{Source: "bellcote", Network: network, Address: address, Title: title, Context: m.Context, Body: m.Body, SentAt: now.UTC().Format(time.RFC3339)}
	for _, f := range m.Fields {
		out.Fields = append(out.Fields, field{f.Name, f.Value})
	}
	for _, bt := range m.Buttons {
		out.Links = append(out.Links, link{bt.Label, bt.URL})
	}
	return json.Marshal(out)
}

func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func trim(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// Sender wraps the chat sender: every alert still goes to its chat, and,
// when that chat registered a webhook, to the webhook too.
type Sender struct {
	Next interface {
		Send(target string, m alert.Message)
	}
	URLOf     func(target string) string
	AddressOf func(target string) (string, bool)
	Network   string
	Client    *http.Client
	Now       func() time.Time
	slots     chan struct{}
}

// NewSender returns a Sender whose client refuses non-public addresses at
// connect time and allows at most 8 deliveries at once.
func NewSender(next interface {
	Send(string, alert.Message)
}, urlOf func(string) string, addressOf func(string) (string, bool), network string) *Sender {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip == nil || !public(ip) {
			return fmt.Errorf("webhook: refusing to connect to %s", host)
		}
		return nil
	}}
	tr := &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second, MaxIdleConns: 20, IdleConnTimeout: 60 * time.Second}
	return &Sender{Next: next, URLOf: urlOf, AddressOf: addressOf, Network: network, Now: time.Now,
		Client: &http.Client{Transport: tr, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// Send delivers to the chat, then to its webhook without blocking the chat.
func (s *Sender) Send(target string, m alert.Message) {
	s.Next.Send(target, m)
	raw := s.URLOf(target)
	if raw == "" {
		return
	}
	addr, _ := s.AddressOf(target)
	if s.slots == nil {
		s.slots = make(chan struct{}, 8)
	}
	select {
	case s.slots <- struct{}{}:
	default:
		log.Printf("webhook: busy, dropped an alert for %s", Masked(raw))
		return
	}
	go func() {
		defer func() { <-s.slots }()
		if err := s.Deliver(context.Background(), raw, addr, m); err != nil {
			log.Printf("webhook: %s: %v", Masked(raw), err)
		}
	}()
}

// Deliver posts one alert, retrying once after a network error or a 5xx.
func (s *Sender) Deliver(ctx context.Context, raw, addr string, m alert.Message) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	body, err := Payload(KindOf(u), addr, s.Network, m, s.Now())
	if err != nil {
		return err
	}
	var last error
	for try := 0; try < 2; try++ {
		if try > 0 {
			time.Sleep(2 * time.Second)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, raw, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Bellcote-Webhook/1")
		resp, err := s.Client.Do(req)
		if err != nil {
			last = err
			continue
		}
		resp.Body.Close()
		if resp.StatusCode < 300 {
			return nil
		}
		last = fmt.Errorf("answered %s", resp.Status)
		if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return last
		}
	}
	return last
}
