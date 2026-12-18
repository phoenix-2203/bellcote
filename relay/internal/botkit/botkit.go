// Package botkit holds what Bellcote's chat bots share: link codes and the
// replies to their commands, built once as alert messages so Telegram and
// Discord say the same thing in the same style.
package botkit

import (
	"bellcote/relay/internal/webhook"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/state"
)

// CodeTTL is how long a link code stays valid.
const CodeTTL = 30 * time.Minute

// Config is what the bots need to know about the deployment.
type Config struct {
	RealmURL string // gnoweb URL of the bell realm, e.g. https://onyx.testnets.gno.land/r/g1.../bell/v0
	PkgPath  string // e.g. gno.land/r/g1.../bell/v0
	ChainID  string // e.g. onyx-1
	RPC      string // e.g. https://rpc.onyx.testnets.gno.land:443
	SignURL  string // optional page that signs Bellcote calls with a browser wallet
	// Exists reports whether a realm or package is deployed on this chain;
	// nil means assume it is. The catalog only offers apps that exist.
	Exists func(pkgPath string) bool
}

func (c Config) has(pkgPath string) bool { return c.Exists == nil || c.Exists(pkgPath) }

func (c Config) sign(action string, kv ...string) string {
	return alert.SignLink(c.SignURL, c.RealmURL, action, kv...)
}

// Menu is the row of command buttons under a bot reply: what makes sense
// next, depending on whether the chat is linked.
func Menu(linked bool) []alert.CommandButton {
	if !linked {
		return []alert.CommandButton{{Label: "🔗 Link this chat", Command: "link"}, {Label: "❓ Help", Command: "help"}}
	}
	return []alert.CommandButton{
		{Label: "📬 Inbox", Command: "inbox"},
		{Label: "➕ Watch an app", Command: "watch"},
		{Label: "📋 My status", Command: "status"},
		{Label: "📡 My watches", Command: "watches"},
		{Label: "🔔 Unmute all", Command: "unmute"},
		{Label: "🛑 Stop alerts", Command: "stop"},
	}
}

// Commands names each command the way the platform spells it.
type Commands struct {
	Link, Inbox, Watch, Status, Watches, Unmute, Stop, Webhook string
}

// NewCode returns a random one-time link code and its sha256 hash.
func NewCode() (code, hash string) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	code = hex.EncodeToString(buf[:])
	sum := sha256.Sum256([]byte(code))
	return code, hex.EncodeToString(sum[:])
}

// StartLink stores a pending code for target and returns the reply that
// asks the user to sign LinkChannel. The code stays secret: what goes on
// chain is state.LinkHash(code, address), so only the intended signer can
// use it.
func StartLink(cfg Config, st *state.Store, target string, now time.Time) alert.Message {
	code, _ := NewCode()
	st.AddPending(code, target, now.Add(CodeTTL))
	return LinkCode(cfg, code)
}

// SampleAlert is what a first-time visitor sees the moment they open the
// bot: a real-looking alert, clearly marked as a sample, so the first ring
// comes before any wallet step.
func SampleAlert(cfg Config) alert.Message {
	m := alert.Message{
		Tone:    alert.Action,
		Icon:    "♟️",
		Title:   "tengen · You were challenged",
		Context: "Sample: g1xh3n…8d6al wants a 9×9 game. You're the opponent.",
		Fields:  []alert.Field{{Name: "Game", Value: "#23"}, {Name: "Block", Value: "1,739,909"}},
		Footer:  "This is a sample. Real alerts arrive once you link this chat below.",
	}
	if i := strings.Index(cfg.RealmURL, "/r/"); i > 0 {
		tengen := Catalog[0].PkgPath
		m.Buttons = []alert.Button{{Label: "Open " + alert.AppName(tengen), URL: cfg.RealmURL[:i] + strings.TrimPrefix(tengen, "gno.land")}}
	}
	return m
}

// phoneNote explains the one step a phone can't do yet.
const phoneNote = "On a phone? If you have the Adena app, the button signs there. If not, do this one step from a computer: open this chat in Telegram Desktop or Discord there. Everything after it works from your phone."

// LinkCode is the reply with a secret link code to sign.
func LinkCode(cfg Config, code string) alert.Message {
	m := alert.Message{
		Tone:    alert.Info,
		Icon:    "🔗",
		Title:   "Link this chat to your wallet",
		Body:    "One approval in Adena. Only a hash goes on chain, never this chat. The code expires in 30 minutes.",
		Buttons: linkButtons(cfg, code),
		Actions: []alert.CommandButton{{Label: "Use the terminal", Command: "term:" + code}},
		Footer:  "On a phone without the Adena app? Open this chat on a computer for this one step.",
	}
	return m
}

// TerminalLink is the gnokey command for linking, sent when someone taps
// "Use the terminal". It hashes the code with their address locally.
func TerminalLink(cfg Config, code string) alert.Message {
	return alert.Message{
		Tone:  alert.Info,
		Icon:  "⌨️",
		Title: "Link from the terminal",
		Body:  "Put your address in place of YOURADDRESS and your key's name in place of YOURKEY.",
		Code: "gnokey maketx call -pkgpath " + cfg.PkgPath + " -func LinkChannel -args " +
			"$(printf '%s' '" + code + ":YOURADDRESS' | shasum -a 256 | cut -d' ' -f1)" +
			" -gas-fee 40000ugnot -gas-wanted 20000000 -chainid " + cfg.ChainID + " -remote " + cfg.RPC + " YOURKEY",
		Footer: "I'll confirm here when it lands.",
	}
}

// TerminalCode reads the code out of a "term:<code>" command.
func TerminalCode(cmd string) (string, bool) {
	code, ok := strings.CutPrefix(cmd, "term:")
	return code, ok && isHex32(code)
}

func isHex32(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// codeExp is when a code made now stops working, in unix seconds. The
// signing page reads it to warn before anyone signs with a dead code.
func codeExp() string {
	return strconv.FormatInt(time.Now().Add(CodeTTL).Unix(), 10)
}

func linkButtons(cfg Config, code string) []alert.Button {
	only := alert.Button{Label: "Link this chat", URL: cfg.sign("link", "code", code, "exp", codeExp())}
	setup := SetupLink(cfg, code)
	if setup == "" {
		return []alert.Button{only}
	}
	only.Label = "Link only"
	return []alert.Button{{Label: "Link and set up alerts", URL: setup}, only}
}

// NotLinked is the reply when a command needs a linked chat.
func NotLinked(c Commands) alert.Message {
	return alert.Message{
		Tone:    alert.Info,
		Icon:    "💤",
		Title:   "This chat isn't linked yet",
		Body:    "Use " + c.Link + " to connect it to your Gno address.",
		Actions: Menu(false),
	}
}

// Status describes a linked chat.
func Status(cfg Config, st *state.Store, target, addr string, now time.Time) alert.Message {
	m := alert.Message{
		Tone:    alert.Success,
		Title:   "Linked",
		Context: alert.ShortAddr(addr),
		Fields: []alert.Field{
			{Name: "Address", Value: addr, Code: true},
			{Name: "Watches", Value: strconv.Itoa(len(st.WatchesOf(addr)))},
		},
		Buttons: inboxButtons(cfg, addr),
		Actions: Menu(true),
		Footer:  alert.Network(cfg.ChainID),
	}
	for _, mu := range st.MutesOf(target, now) {
		left := mu.Until.Sub(now).Round(time.Minute)
		m.Fields = append(m.Fields, alert.Field{Name: "Muted", Value: alert.ShortPkg(mu.Source) + " for " + humanDuration(left)})
	}
	return m
}

// maxWatchFields keeps a watch list readable.
const maxWatchFields = 10

// Watches lists the watches of a linked address.
func Watches(cfg Config, st *state.Store, addr string) alert.Message {
	ws := st.WatchesOf(addr)
	m := alert.Message{
		Tone:    alert.Info,
		Icon:    "📡",
		Title:   "Your watches",
		Context: alert.ShortAddr(addr),
		Buttons: inboxButtons(cfg, addr),
		Actions: Menu(true),
	}
	if len(ws) == 0 {
		m.Body = "No watches yet. A watch alerts you when a realm emits an event, optionally only when one of its fields is your address."
		return m
	}
	for i, w := range ws {
		if i == maxWatchFields {
			m.Fields = append(m.Fields, alert.Field{Name: "More", Value: fmt.Sprintf("%d more in your inbox", len(ws)-i)})
			break
		}
		when := "every time"
		if k, v, ok := strings.Cut(w.AttrKey, ":"); ok && k != "" && v != "" {
			if isHash(v) {
				v = "the one you picked"
			}
			when = "when " + strings.ToLower(alert.Humanize(k)) + " is " + v
		} else if w.AttrKey != "" {
			when = "when you're the " + strings.ToLower(alert.Humanize(w.AttrKey))
		}
		m.Fields = append(m.Fields, alert.Field{
			Name:  "#" + strconv.FormatUint(w.ID, 10) + " · " + alert.ShortPkg(w.PkgPath),
			Value: alert.Humanize(w.EventType) + ", " + when,
		})
	}
	return m
}

// Webhook shows, sets or removes the URL that also gets a chat's alerts.
// arg is "" to show it, "off" to remove it, or the URL. It reports whether
// state changed.
func Webhook(c Commands, st *state.Store, target, arg string, linked bool) (alert.Message, bool) {
	if !linked {
		return NotLinked(c), false
	}
	how := []alert.Field{
		{Name: "Slack", Value: "An incoming webhook URL from hooks.slack.com"},
		{Name: "Discord", Value: "A channel webhook URL from discord.com/api/webhooks"},
		{Name: "Anything else", Value: "Any https:// URL that accepts a JSON POST"},
	}
	arg = strings.TrimSpace(arg)
	switch strings.ToLower(arg) {
	case "":
		cur := st.Webhook(target)
		if cur == "" {
			return alert.Message{Tone: alert.Info, Icon: "🪝", Title: "No webhook yet",
				Body:   "Every alert in this chat can also go to a URL, so a team's Slack or its own backend hears about it too. Send " + c.Webhook + " followed by the URL.",
				Fields: how, Actions: Menu(true)}, false
		}
		return alert.Message{Tone: alert.Success, Icon: "🪝", Title: "Webhook on",
			Context: webhook.Masked(cur),
			Body:    "Every alert here also goes to this URL. Send " + c.Webhook + " off to stop.", Actions: Menu(true)}, false
	case "off", "stop", "remove":
		if st.Webhook(target) == "" {
			return alert.Message{Tone: alert.Info, Icon: "🪝", Title: "No webhook to remove", Actions: Menu(true)}, false
		}
		st.SetWebhook(target, "")
		return alert.Message{Tone: alert.Warning, Icon: "🪝", Title: "Webhook removed", Body: "Alerts stay in this chat only.", Actions: Menu(true)}, true
	}
	u, kind, err := webhook.Check(arg)
	if err != nil {
		return alert.Message{Tone: alert.Warning, Icon: "🪝", Title: "That URL can't be used", Body: "It " + strings.TrimPrefix(err.Error(), "that ") + ".", Fields: how}, false
	}
	st.SetWebhook(target, u)
	where := map[webhook.Kind]string{webhook.Slack: "Slack", webhook.Discord: "a Discord channel", webhook.JSON: "your URL, as JSON"}[kind]
	return alert.Message{Tone: alert.Success, Icon: "🪝", Title: "Webhook on",
		Context: webhook.Masked(u),
		Body:    "Every alert in this chat now also goes to " + where + ". Send " + c.Webhook + " off to stop.", Actions: Menu(true)}, true
}

// Stopped confirms that a chat no longer gets alerts.
func Stopped(cfg Config, addr string) alert.Message {
	return alert.Message{
		Tone:    alert.Warning,
		Icon:    "🔕",
		Title:   "Alerts stopped",
		Context: alert.ShortAddr(addr),
		Body:    "This chat won't get alerts for this address any more. To remove the link on chain as well, call Unlink.",
		Buttons: []alert.Button{{Label: "✍️ Unlink on chain", URL: cfg.sign("unlink")}},
		Actions: Menu(false),
	}
}

// Unmuted confirms that every mute in a chat was lifted.
func Unmuted(n int, linked bool) alert.Message {
	if n == 0 {
		return alert.Message{Tone: alert.Info, Icon: "🔔", Title: "Nothing is muted here", Actions: Menu(linked)}
	}
	return alert.Message{Tone: alert.Success, Icon: "🔔", Title: "Unmuted", Body: fmt.Sprintf("%d %s can reach this chat again.", n, plural(n, "source", "sources")), Actions: Menu(linked)}
}

// Help lists the commands.
func Help(c Commands, linked bool) alert.Message {
	return alert.Message{
		Tone:    alert.Info,
		Icon:    "🔔",
		Title:   "Bellcote",
		Context: "Gno.land rings when it's your turn.",
		Body:    "I tell you when something on Gno.land needs you: a realm you watch emits an event about you, or an app you allowed sends you a notice.",
		Fields: []alert.Field{
			{Name: c.Link, Value: "Link this chat to your Gno address"},
			{Name: c.Inbox, Value: "Your latest alerts and notices"},
			{Name: c.Watch, Value: "Apps you can watch, or add a realm path after it"},
			{Name: c.Status, Value: "Show the linked address and mutes"},
			{Name: c.Watches, Value: "List your watches"},
			{Name: c.Unmute, Value: "Lift every mute in this chat"},
			{Name: c.Webhook, Value: "Also send this chat's alerts to Slack or any URL"},
			{Name: c.Stop, Value: "Stop alerts in this chat"},
		},
		Actions: Menu(linked),
	}
}

func inboxButtons(cfg Config, addr string) []alert.Button {
	return []alert.Button{
		{Label: "Open inbox", URL: cfg.RealmURL + ":u/" + addr},
		{Label: "✍️ Add a watch", URL: cfg.sign("watch")},
	}
}

func humanDuration(d time.Duration) string {
	if d < time.Minute {
		return "under a minute"
	}
	h, m := int(d.Hours()), int(d.Minutes())%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// isHash says whether a fixed-value watch stores a SHA-256 prefix rather
// than the value itself (see engine.watchMatches).
func isHash(v string) bool {
	if len(v) != 32 {
		return false
	}
	for _, c := range v {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
