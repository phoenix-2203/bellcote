// Package engine turns indexed transactions into relay state and messages.
//
// Bellcote's own events rebuild the relay's view of the chain (watches,
// channel links). Notices are delivered to the recipient's linked chats.
// Events from any other realm are matched against watches. Every rule about
// who may reach whom was already enforced on chain; the engine only routes.
package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/indexer"
	"bellcote/relay/internal/state"
)

// Sender delivers a message to a target such as "tg:123" or "dc:456".
type Sender interface {
	Send(target string, m alert.Message)
}

// Config controls routing.
type Config struct {
	BellPkg     string // e.g. gno.land/r/g1.../bell/v0
	GnowebURL   string // e.g. https://onyx.testnets.gno.land
	TxURLFormat string // optional, e.g. "https://explorer.example/tx/%s"
	ChainID     string // e.g. onyx-1, shown as the network name
	SignURL     string // optional page that signs Bellcote calls with a browser wallet
	// MaxAlertAge is how many blocks old an event may be and still alert.
	// Older events (seen while catching up after downtime) update state
	// but are not sent, so a restart never floods users with stale alerts.
	MaxAlertAge int64
	// Decimals finds a GRC20 token's decimals by its ID, so payments show
	// "102 HUSD" rather than base units. Optional.
	Decimals func(tokenID string) (int, bool)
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
			e.handleBell(ev, key, tx.Height, fresh)
			continue
		}
		e.handleWatched(ev, tx, key, fresh)
	}
	if fresh {
		e.confirmReads(tx)
	}
	e.st.Advance(tx.Height)
}

// confirmReads tells the chat when the user marked notices read, so a tap
// on Mark read gets an answer. One notice names it; Mark all read says how
// many. Dismissing also marks a notice read first: that stays quiet.
func (e *Engine) confirmReads(tx indexer.Tx) {
	var to string
	var ids []uint64
	for _, ev := range tx.Events() {
		if !ev.IsGno() || ev.PkgPath != e.cfg.BellPkg {
			continue
		}
		switch ev.Type {
		case "NoticeDismissed", "NoticesCleared":
			return
		case "NoticeRead":
			who, _ := ev.Attr("to")
			idStr, _ := ev.Attr("id")
			id, err := strconv.ParseUint(idStr, 10, 64)
			if err != nil || (to != "" && who != to) {
				return
			}
			to = who
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	m := alert.Message{Tone: alert.Success, Icon: "✅", Context: alert.ShortAddr(to), Footer: e.network(),
		Buttons: []alert.Button{{Label: "Inbox", URL: e.inboxURL(to)}}}
	if len(ids) == 1 {
		m.Title = "Marked read"
		if t, ok := e.st.NoticeTitle(to, ids[0]); ok {
			m.Body = t + ". The read receipt is on chain, so the sender can see it."
		} else {
			m.Body = "Notice #" + strconv.FormatUint(ids[0], 10) + ". The read receipt is on chain, so the sender can see it."
		}
	} else {
		m.Title = strconv.Itoa(len(ids)) + " notices marked read"
		m.Body = "Their read receipts are on chain."
	}
	e.deliver(to, tx.Hash+"/read", m, true)
}

func (e *Engine) handleBell(ev indexer.Event, key string, height int64, fresh bool) {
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
		if target, ok := e.st.ClaimPending(user, attr("code_hash"), e.now()); ok {
			e.st.Link(target, user)
			e.out.Send(target, e.linkedMessage(user))
		}
	case "ChannelUnlinked":
		user := attr("user")
		for _, target := range e.st.UnlinkAddress(user) {
			if fresh {
				e.out.Send(target, alert.Message{
					Tone:    alert.Warning,
					Title:   "Chat unlinked",
					Context: alert.ShortAddr(user),
					Body:    "This chat was unlinked on chain, so alerts for this address stop here. Ask me for a new code to link it again.",
					Footer:  e.network(),
				})
			}
		}
	case "Notice":
		m := e.noticeMessage(ev, height)
		id, _ := strconv.ParseUint(attr("id"), 10, 64)
		e.st.AddRecent(attr("to"), state.Recent{
			Key: key, Kind: "notice", Title: m.Title, Context: m.Context, Source: attr("from"),
			NoticeID: id, Height: height, Time: e.now(),
		})
		e.deliver(attr("to"), key, m, fresh)
	case "NoticeRead":
		if id, err := strconv.ParseUint(attr("id"), 10, 64); err == nil {
			e.st.MarkNoticeRead(attr("to"), id)
		}
	case "NoticeDismissed":
		if id, err := strconv.ParseUint(attr("id"), 10, 64); err == nil {
			e.st.DropNotice(attr("to"), id)
		}
	case "NoticesCleared":
		e.st.DropReadNotices(attr("to"))
	case "NoticeRefused":
		// Only a full inbox is the recipient's to fix; other refusals are the
		// sender's business. Say it once a day at most.
		to := attr("to")
		if attr("reason") != "inbox_full" || !fresh || !e.st.Remind(to, "inbox_full", e.now(), 24*time.Hour) {
			return
		}
		e.deliver(to, key, alert.Message{
			Tone:    alert.Warning,
			Icon:    "📭",
			Title:   "Your Bellcote inbox is full",
			Context: alert.ShortAddr(to),
			Body:    "Every notice in it is unread, so new ones are being turned away. Nothing you haven't read is ever overwritten: read or clear a few to make room.",
			Buttons: []alert.Button{
				{Label: "✍️ Mark all read", URL: e.sign("readall")},
				{Label: "Inbox", URL: e.inboxURL(to)},
			},
			Footer: e.network(),
		}, fresh)
	}
}

func (e *Engine) handleWatched(ev indexer.Event, tx indexer.Tx, key string, fresh bool) {
	for _, w := range e.st.WatchesFor(ev.PkgPath, ev.Type) {
		if !watchMatches(ev, w) {
			continue
		}
		m := e.watchMessage(ev, tx, w)
		e.st.AddRecent(w.Owner, state.Recent{
			Key: key, Kind: "watch", Title: m.Title, Context: m.Context, Source: ev.PkgPath,
			Height: tx.Height, Time: e.now(),
		})
		e.deliver(w.Owner, key, m, fresh)
	}
}

// deliver sends m to every target linked to addr, once per target per
// event, skipping chats that muted its source.
func (e *Engine) deliver(addr, key string, m alert.Message, fresh bool) {
	if !fresh {
		return
	}
	for _, target := range e.st.TargetsOf(addr) {
		if m.MuteKey != "" && e.st.IsMuted(target, m.MuteKey, e.now()) {
			continue
		}
		if e.st.MarkSent(key + "/" + target) {
			e.out.Send(target, m)
		}
	}
}

func (e *Engine) linkedMessage(user string) alert.Message {
	return alert.Message{
		Tone:    alert.Success,
		Title:   "Chat linked",
		Context: alert.ShortAddr(user),
		Body:    "You'll hear from Bellcote here when something on Gno.land needs you. Watch a realm you use, or let a realm message you directly.",
		Fields:  []alert.Field{{Name: "Address", Value: user, Code: true}},
		Buttons: []alert.Button{
			{Label: "Open inbox", URL: e.inboxURL(user)},
			{Label: "✍️ Add a watch", URL: e.sign("watch")},
			{Label: "✍️ Allow a realm", URL: e.sign("allow")},
		},
		Actions: []alert.CommandButton{{Label: "➕ Watch an app", Command: "watch"}, {Label: "📬 Inbox", Command: "inbox"}},
		Footer:  e.network(),
	}
}

func (e *Engine) noticeMessage(ev indexer.Event, height int64) alert.Message {
	attr := func(k string) string { v, _ := ev.Attr(k); return v }
	from := attr("from")
	app := alert.AppName(from)
	m := alert.Message{
		Tone:  alert.Action,
		Icon:  "✉️",
		Title: alert.Clean(app+" · "+attr("title"), 140),
	}
	id := attr("id")
	if id != "" {
		m.Context = "Notice #" + id + ". Open the app to act on it."
	} else {
		m.Context = "Open the app to act on it."
	}
	open := e.absLink(attr("link"))
	if open == "" && from != "" {
		open = e.realmURL(from)
	}
	if open != "" {
		m.Buttons = append(m.Buttons, alert.Button{Label: "Open " + alert.Clean(app, 40), URL: open})
	}
	if id != "" {
		m.Buttons = append(m.Buttons, alert.Button{Label: "Mark read", URL: e.sign("ack", "id", id)})
	}
	m.Buttons = append(m.Buttons, alert.Button{Label: "Inbox", URL: e.inboxURL(attr("to"))})
	if from != "" {
		m.MuteKey, m.MuteName = alert.KeyFor(from), app
		e.st.RememberSource(m.MuteKey, from)
	}
	return m
}

// maxFields caps how many event attributes an alert shows.
const maxFields = 6

func (e *Engine) watchMessage(ev indexer.Event, tx indexer.Tx, w state.Watch) alert.Message {
	app := alert.ShortPkg(ev.PkgPath)
	name := alert.AppName(ev.PkgPath)
	what := alert.Humanize(ev.Type)
	m := alert.Message{Tone: alert.Action, Icon: "🔔"}
	matched := w.AttrKey // the field the context line already speaks for
	if key, _, fixed := fixedValue(ev, w.AttrKey); fixed {
		matched = key
		v, _ := ev.Attr(key)
		if n, ok := idField(key, v); ok {
			m.Context = n + " #" + v
		} else {
			if alert.IsRealmPath(v) {
				v = alert.ShortPkg(v)
			}
			m.Context = alert.Clean(alert.Humanize(key)+": "+v, 120)
		}
	} else if w.AttrKey != "" {
		m.Context = alert.Sentence(alert.Role(w.AttrKey))
	}
	p, known := profileFor(ev)
	if known {
		what = p.title
		if p.app != "" {
			name = p.app
		}
		if p.icon != "" {
			m.Icon = p.icon
		}
		if p.context != "" {
			m.Context = p.context
		}
		if p.say != nil {
			if c := p.say(ev); c != "" {
				m.Context = c
			}
		}
	}
	// The first line is what a lock screen shows: the app, then what happened.
	if !known || p.app == "" {
		name = displayName(ev.PkgPath)
	}
	m.Title = alert.Clean(name+" · "+what, 80)
	// A native amount: an "asset" or "denom" of ugnot means the event's
	// amounts are in ugnot, so they read as GNOT and the asset line goes.
	native := false
	for _, k := range []string{"asset", "denom"} {
		if v, ok := ev.Attr(k); ok && v == "ugnot" {
			native = true
		}
	}
	var shown int
	for _, a := range ev.Attrs {
		if a.Key == matched || (known && p.hide[a.Key]) {
			continue // the reader, or already said in the context line
		}
		if native && (a.Key == "asset" || a.Key == "denom") {
			continue
		}
		if isBlob(a.Value) || strings.TrimSpace(a.Value) == "" {
			continue // a key or hash means nothing in a chat, and an empty field says nothing
		}
		if shown == maxFields {
			break
		}
		shown++
		f := alert.Field{Name: alert.Clean(alert.Humanize(a.Key), 40), Value: alert.Clean(a.Value, 80)}
		if n, ok := idField(a.Key, a.Value); ok {
			f = alert.Field{Name: n, Value: "#" + a.Value}
		} else if a.Key == "value" && ev.Type == "Transfer" {
			f = alert.Field{Name: "Amount", Value: e.amount(a.Value, p, known)}
		} else if native && isAmountKey(a.Key) {
			if _, err := strconv.ParseUint(a.Value, 10, 64); err == nil {
				f.Value = alert.Amount(a.Value, 6) + " GNOT"
				f.Name = "Amount"
				if a.Key != "amount" {
					f.Name = alert.Clean(alert.Humanize(strings.TrimSuffix(strings.TrimSuffix(a.Key, "_ugnot"), "Ugnot")), 40)
				}
			}
		}
		switch {
		case strings.HasSuffix(f.Value, " GNOT") || f.Name == "Amount" || strings.HasPrefix(f.Value, "#"):
		case a.Value == w.Owner:
			f.Value = "You"
		case alert.IsAddress(a.Value):
			f.Value, f.Code = alert.ShortAddr(a.Value), true
		case alert.IsRealmPath(a.Value):
			f.Value, f.Code = alert.Clean(alert.ShortPkg(a.Value), 80), true
		}
		if f.Value == "" {
			f.Value = "—"
		}
		m.Fields = append(m.Fields, f)
	}
	if known {
		m.Fields = append(m.Fields, p.extra...)
	}
	m.Fields = append(m.Fields, alert.Field{Name: "Block", Value: alert.Thousands(tx.Height)})
	open := alert.Button{Label: "Open " + alert.Clean(displayName(ev.PkgPath), 40), URL: e.realmURL(ev.PkgPath)}
	if known && p.link != nil {
		open = alert.Button{Label: p.linkLabel, URL: e.realmURL(ev.PkgPath) + p.link(w.Owner)}
	} else if known && p.openPkg != "" {
		open = alert.Button{Label: "Open " + tokenName(p.openPkg), URL: e.realmURL(p.openPkg)}
	}
	m.Buttons = append(m.Buttons, open)
	if e.cfg.TxURLFormat != "" {
		m.Buttons = append(m.Buttons, alert.Button{Label: "View transaction", URL: fmt.Sprintf(e.cfg.TxURLFormat, url.PathEscape(tx.Hash))})
	}
	m.Buttons = append(m.Buttons, alert.Button{Label: "Inbox", URL: e.inboxURL(w.Owner)})
	m.MuteKey, m.MuteName = alert.KeyFor(ev.PkgPath), displayName(ev.PkgPath)
	if known && p.openPkg != "" {
		m.MuteName = tokenName(p.openPkg)
	}
	_ = app
	e.st.RememberSource(m.MuteKey, ev.PkgPath)
	return m
}

// idField turns "gameID: 23" into "Game: #23".
func idField(key, value string) (string, bool) {
	if _, err := strconv.ParseUint(value, 10, 64); err != nil {
		return "", false
	}
	for _, suf := range []string{"ID", "Id", "_id"} {
		if base, ok := strings.CutSuffix(key, suf); ok && base != "" {
			return alert.Clean(alert.Humanize(base), 40), true
		}
	}
	return "", false
}

// profile words a well-known event better than its raw name.
type profile struct {
	title     string
	icon      string
	app       string // names the app when the event comes from a shared package
	context   string // replaces the role line
	say       func(ev indexer.Event) string
	hide      map[string]bool // attributes the context line already covers
	linkLabel string
	link      func(owner string) string // path after the realm's URL
	openPkg   string                    // realm to open instead of the event's package
	unit      string                    // what a Transfer's value counts, if known
	token     string                    // a GRC20 token's ID, for its decimals
	symbol    string                    // and its symbol
	extra     []alert.Field             // shown after the event's own fields
}

// amount writes a Transfer's value. Wrapped GNOT counts ugnot, so it is shown
// in GNOT; other GRC20 tokens use the decimals they were created with. When
// the decimals can't be found the raw count is shown, labelled as such.
func (e *Engine) amount(v string, p profile, known bool) string {
	switch {
	case known && p.unit == "ugnot":
		return alert.Amount(v, 6) + " GNOT"
	case known && p.token != "" && p.symbol != "" && e.cfg.Decimals != nil:
		if d, ok := e.cfg.Decimals(p.token); ok {
			return alert.Amount(v, d) + " " + p.symbol
		}
	}
	unit := "base units"
	if known && p.unit != "" {
		unit = p.unit
	}
	return alert.Thousands64(v) + " " + unit
}

// profileFor returns wording for events Bellcote knows. Crier is an inbox
// other realms write to; its Noticed event names the recipient but not the
// title, so the alert says what it is and opens the reader's Crier inbox.
func profileFor(ev indexer.Event) (profile, bool) {
	attr := func(k string) string { v, _ := ev.Attr(k); return v }
	switch {
	case ev.Type == "ChallengeCreated" && strings.Contains(ev.PkgPath, "/tengen/"):
		return profile{
			title: "You were challenged",
			icon:  "♟️",
			say: func(ev indexer.Event) string {
				who, size := attr("creator"), alert.Clean(attr("size"), 4)
				if !alert.IsAddress(who) {
					return "You're the opponent."
				}
				game := "a game"
				if size != "" {
					game = "a " + size + "×" + size + " game"
				}
				return alert.ShortAddr(who) + " wants " + game + ". You're the opponent."
			},
			hide: map[string]bool{"creator": true, "size": true, "gameID": false},
		}, true
	case ev.Type == "FactChanged" && strings.Contains(ev.PkgPath, "/kini/"):
		// Kini facts are "<source realm>:<name>": say the name and its new
		// value, and name the source realm the way people know it.
		fact := attr("fact")
		name, source := fact, ""
		if i := strings.LastIndexByte(fact, ':'); i > 0 {
			source, name = fact[:i], fact[i+1:]
		}
		ctx := "A fact you follow on Kini changed."
		if note := alert.Clean(attr("note"), 120); note != "" {
			ctx = alert.Sentence(note)
		}
		p := profile{
			title:   alert.Clean(name, 40) + " is now " + alert.Clean(attr("value"), 30),
			icon:    "📰",
			context: ctx,
			hide:    map[string]bool{"fact": true, "value": true, "note": true},
		}
		if source != "" {
			p.extra = []alert.Field{{Name: "Source", Value: alert.Clean(alert.ShortPkg(source), 60), Code: true}}
		}
		return p, true
	case ev.Type == "Claimed" && strings.HasSuffix(ev.PkgPath, "/coo"):
		p := profile{title: "Gift claimed", icon: "🎁", hide: map[string]bool{"keeper": true, "shortfall": true, "claimFee": true, "card": true, "claimed": true, "maxClaims": true}}
		if c, m := attr("claimed"), attr("maxClaims"); c != "" && m != "" {
			p.extra = []alert.Field{{Name: "Claims", Value: alert.Clean(c, 12) + " of " + alert.Clean(m, 12)}}
		}
		return p, true
	case ev.Type == "CampaignClosed" && strings.HasSuffix(ev.PkgPath, "/coo"):
		return profile{title: "Campaign closed", icon: "↩️"}, true
	case ev.Type == "Poked" && strings.HasSuffix(ev.PkgPath, "/poke/v1"):
		ctx := "Someone poked you."
		if from := attr("from"); alert.IsAddress(from) {
			ctx = alert.ShortAddr(from) + " poked you."
		}
		if msg := alert.Clean(attr("message"), 100); msg != "" {
			ctx += " \"" + msg + "\""
		}
		return profile{title: "You got poked", icon: "👉", context: ctx, hide: map[string]bool{"from": true, "message": true, "count": true}}, true
	case ev.Type == "Drawn" && strings.Contains(ev.PkgPath, "/arisanku"):
		return profile{title: "You won the pot", icon: "🏆", context: "Your savings circle drew you this round."}, true
	case ev.Type == "PositionClosed" && strings.Contains(ev.PkgPath, "/hearth/"):
		return profile{title: "Your position closed", icon: "📉", context: "One of your positions was closed."}, true
	case ev.Type == "Noticed" && strings.Contains(ev.PkgPath, "/crier/"):
		return profile{
			title:   "New notice in your Crier inbox",
			icon:    "✉️",
			context: "A realm left you a notice in Crier.",
			say: func(ev indexer.Event) string {
				from := attr("from")
				if !alert.IsRealmPath(from) {
					return ""
				}
				kind := alert.Clean(attr("kind"), 24)
				if kind != "" {
					return alert.AppName(from) + " left you a notice (" + kind + ")."
				}
				return alert.AppName(from) + " left you a notice."
			},
			hide:      map[string]bool{"from": true, "kind": true, "id": true},
			linkLabel: "Open Crier inbox",
			link:      func(owner string) string { return ":inbox/" + owner },
		}, true
	// Every GRC20 token reports transfers through the shared grc20 package;
	// its token attribute is "<realm>.<SYMBOL>.<slug>".
	case ev.Type == "Transfer" && strings.HasPrefix(ev.PkgPath, "gno.land/p/nt/grc20/"):
		token := attr("token")
		realm, symbol := token, ""
		if i := strings.LastIndex(token, "/"); i >= 0 {
			if parts := strings.Split(token[i:], "."); len(parts) >= 2 {
				realm = token[:i] + parts[0]
				symbol = alert.Clean(parts[1], 16)
			}
		}
		p := profile{title: "Tokens received", icon: "💸", app: "Payment", hide: map[string]bool{"token": true, "from": true}, token: token, symbol: symbol}
		if symbol != "" {
			p.title = symbol + " received"
		}
		if from := attr("from"); alert.IsAddress(from) {
			p.context = "From " + alert.ShortAddr(from) + "."
		}
		if alert.IsRealmPath(realm) {
			p.openPkg = realm
			p.app = tokenName(realm)
		}
		if realm == wugnotRealm {
			// Wrapped GNOT: one wugnot unit is one ugnot.
			p.unit, p.title = "ugnot", "Payment received"
			return p, true
		}
		// Anyone can deploy a token and give it any name or symbol, so only
		// wugnot itself says "Payment received". Every other token names its
		// symbol and shows which realm issued it, and one that borrows
		// wugnot's name is told apart by its issuer.
		if alert.IsRealmPath(realm) {
			if official := tokenName(wugnotRealm); strings.EqualFold(p.app, official) || strings.EqualFold(symbol, official) {
				p.app = issuer(realm)
			}
			p.extra = []alert.Field{{Name: "Token", Value: issuer(realm), Code: true}}
		}
		return p, true
	}
	return profile{}, false
}

const wugnotRealm = "gno.land/r/gnoland/wugnot"

// issuer names a token's realm in full, with its namespace, so a token can't
// pass for another of the same name: "g1evil…9xyz/wugnot".
func issuer(realm string) string {
	p := strings.TrimPrefix(strings.TrimPrefix(realm, "gno.land/"), "r/")
	if i := strings.Index(p, "/"); i > 0 && alert.IsAddress(p[:i]) {
		p = alert.ShortAddr(p[:i]) + p[i:]
	}
	return alert.Clean(p, 60)
}

// tokenName is the last part of a token realm's path, without a version:
// gno.land/r/gnoland/wugnot is "wugnot".
func tokenName(realm string) string {
	s := alert.AppName(realm)
	if i := strings.LastIndex(s, "/"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (e *Engine) sign(action string, kv ...string) string {
	return alert.SignLink(e.cfg.SignURL, e.realmURL(e.cfg.BellPkg), action, kv...)
}

func (e *Engine) network() string { return alert.Network(e.cfg.ChainID) }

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

// watchMatches reports whether a watched event is for this watch. An
// attribute key on its own matches when that attribute is the watcher's
// address. "key:value" matches a fixed value instead, so people can follow one
// thing rather than everything that names them: the attribute equals value,
// or value is the first 32 hex digits of the attribute's SHA-256. The hash is
// for values a watch can't hold (over 64 characters, or with a "/"), such as
// a realm path or a Kini fact key.
func watchMatches(ev indexer.Event, w state.Watch) bool {
	if w.AttrKey == "" {
		return true
	}
	key, want, fixed := fixedValue(ev, w.AttrKey)
	v, ok := ev.Attr(key)
	if !ok {
		return false
	}
	if !fixed {
		return v == w.Owner
	}
	if v == want {
		return true
	}
	sum := sha256.Sum256([]byte(v))
	return len(want) == 32 && want == hex.EncodeToString(sum[:16])
}

// fixedValue splits a watch's "key:value" at the first colon. An event that
// has an attribute with the whole name keeps the old meaning, so a key that
// itself contains a colon still matches the watcher's address.
func fixedValue(ev indexer.Event, attrKey string) (key, want string, fixed bool) {
	if _, ok := ev.Attr(attrKey); ok {
		return attrKey, "", false
	}
	i := strings.IndexByte(attrKey, ':')
	if i <= 0 || i == len(attrKey)-1 {
		return attrKey, "", false
	}
	return attrKey[:i], attrKey[i+1:], true
}

// isBlob spots a public key, hash or signature: 40 or more hex digits that
// aren't an address. Shown in a chat it's noise, so watch alerts leave it out.
func isBlob(v string) bool {
	v = strings.TrimPrefix(v, "0x")
	if len(v) < 40 || alert.IsAddress(v) {
		return false
	}
	for _, c := range v {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// isAmountKey says whether a field holds an amount of the event's asset.
func isAmountKey(k string) bool {
	k = strings.ToLower(k)
	return k == "amount" || strings.HasPrefix(k, "amount") || strings.HasSuffix(k, "_ugnot") || strings.HasSuffix(k, "ugnot") || strings.HasPrefix(k, "refunded") || k == "pot"
}

// displayName is an app's name as a heading: "coo" from
// gno.land/r/nym-coogift777/coo reads "Coo". A name that still has a path in
// it ("acme/quests") is left as it is.
func displayName(pkg string) string {
	n := alert.AppName(pkg)
	if strings.Contains(n, "/") {
		return n
	}
	return alert.Title(n)
}
