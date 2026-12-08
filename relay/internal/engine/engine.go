// Package engine turns indexed transactions into relay state and messages.
//
// Bellcote's own events rebuild the relay's view of the chain (watches,
// channel links). Notices are delivered to the recipient's linked chats.
// Events from any other realm are matched against watches. Every rule about
// who may reach whom was already enforced on chain; the engine only routes.
package engine

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"bellcote/relay/internal/indexer"
	"bellcote/relay/internal/state"
)

// Sender delivers a message to a target such as "tg:123" or "dc:456".
type Sender interface {
	Send(target, text string)
}

// Config controls routing.
type Config struct {
	BellPkg     string // e.g. gno.land/r/g1.../bell/v0
	GnowebURL   string // e.g. https://onyx.testnets.gno.land
	TxURLFormat string // optional, e.g. "https://explorer.example/tx/%s"
	// MaxAlertAge is how many blocks old an event may be and still alert.
	// Older events (seen while catching up after downtime) update state
	// but are not sent, so a restart never floods users with stale alerts.
	MaxAlertAge int64
}

// Engine routes transactions.
type Engine struct {
	cfg Config
	st  *state.Store
	out Sender
	now func() time.Time
}

// New returns an engine.
func New(cfg Config, st *state.Store, out Sender) *Engine {
	return &Engine{cfg: cfg, st: st, out: out, now: time.Now}
}

// SetClock replaces the clock, for tests.
func (e *Engine) SetClock(now func() time.Time) { e.now = now }

// HandleTx processes one transaction. head is the latest known block height,
// used to decide whether an event is fresh enough to alert.
func (e *Engine) HandleTx(tx indexer.Tx, head int64) {
	fresh := head-tx.Height <= e.cfg.MaxAlertAge
	for i, ev := range tx.Events() {
		if !ev.IsGno() {
			continue
		}
		key := tx.Hash + "/" + strconv.Itoa(i)
		if ev.PkgPath == e.cfg.BellPkg {
			e.handleBell(ev, key, fresh)
			continue
		}
		e.handleWatched(ev, tx, key, fresh)
	}
	e.st.Advance(tx.Height)
}

func (e *Engine) handleBell(ev indexer.Event, key string, fresh bool) {
	attr := func(k string) string { v, _ := ev.Attr(k); return v }
	switch ev.Type {
	case "WatchAdded":
		id, err := strconv.ParseUint(attr("id"), 10, 64)
		if err != nil {
			return
		}
		e.st.PutWatch(state.Watch{
			ID:        id,
			Owner:     attr("owner"),
			PkgPath:   attr("pkg_path"),
			EventType: attr("event_type"),
			AttrKey:   attr("attr_key"),
		})
	case "WatchRemoved":
		if id, err := strconv.ParseUint(attr("id"), 10, 64); err == nil {
			e.st.RemoveWatch(id)
		}
	case "ChannelLinkRequested":
		user := attr("user")
		if target, ok := e.st.TakePending(attr("code_hash"), e.now()); ok {
			e.st.Link(target, user)
			e.out.Send(target, "Linked to "+user+". You'll get a message here when something on Gno.land needs you.\n\nNext: open your inbox at "+e.inboxURL(user)+" to add watches or allow realms.")
		}
	case "ChannelUnlinked":
		for _, target := range e.st.UnlinkAddress(attr("user")) {
			if fresh {
				e.out.Send(target, "This chat was unlinked from "+attr("user")+" on chain. Ask the bot for a new code to link again.")
			}
		}
	case "Notice":
		to := attr("to")
		text := "🔔 " + clean(attr("title"), 140) + "\nFrom " + clean(attr("from"), 120)
		if link := e.absLink(attr("link")); link != "" {
			text += "\n" + link
		}
		e.deliver(to, key, text, fresh)
	}
}

func (e *Engine) handleWatched(ev indexer.Event, tx indexer.Tx, key string, fresh bool) {
	for _, w := range e.st.WatchesFor(ev.PkgPath, ev.Type) {
		if w.AttrKey != "" {
			if v, ok := ev.Attr(w.AttrKey); !ok || v != w.Owner {
				continue
			}
		}
		e.deliver(w.Owner, key, e.formatWatched(ev, tx), fresh)
	}
}

// deliver sends text to every target linked to addr, once per target per event.
func (e *Engine) deliver(addr, key, text string, fresh bool) {
	if !fresh {
		return
	}
	for _, target := range e.st.TargetsOf(addr) {
		if e.st.MarkSent(key + "/" + target) {
			e.out.Send(target, text)
		}
	}
}

func (e *Engine) formatWatched(ev indexer.Event, tx indexer.Tx) string {
	var b strings.Builder
	b.WriteString("🔔 " + clean(ev.Type, 64) + " on " + clean(ev.PkgPath, 120) + "\n")
	for i, a := range ev.Attrs {
		if i == 6 {
			b.WriteString(fmt.Sprintf("…and %d more\n", len(ev.Attrs)-6))
			break
		}
		b.WriteString(clean(a.Key, 40) + ": " + clean(a.Value, 80) + "\n")
	}
	b.WriteString(e.realmURL(ev.PkgPath))
	if e.cfg.TxURLFormat != "" {
		b.WriteString("\n" + fmt.Sprintf(e.cfg.TxURLFormat, tx.Hash))
	}
	return b.String()
}

func (e *Engine) realmURL(pkgPath string) string {
	return strings.TrimRight(e.cfg.GnowebURL, "/") + strings.TrimPrefix(pkgPath, "gno.land")
}

func (e *Engine) inboxURL(user string) string {
	return e.realmURL(e.cfg.BellPkg) + ":u/" + user
}

// absLink turns a notice link into a full URL. The realm already allowed
// only https:// links and gnoweb paths.
func (e *Engine) absLink(link string) string {
	switch {
	case strings.HasPrefix(link, "https://"):
		return link
	case strings.HasPrefix(link, "/") && !strings.HasPrefix(link, "//"):
		return strings.TrimRight(e.cfg.GnowebURL, "/") + link
	}
	return ""
}

// clean strips control characters and caps length, so a realm cannot break
// the message layout.
func clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
