package botkit

import (
	"strconv"
	"strings"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/state"
)

// Preset is a ready-made watch on a live realm that already emits an
// event naming the person it concerns. None of these realms integrated
// Bellcote; their events were found by scanning the chain.
type Preset struct {
	Name      string // short, for buttons
	What      string // when it alerts, in words
	PkgPath   string
	EventType string
	AttrKey   string
	NeedsV2   bool   // watches on gno.land/p/ packages need bell/v2
	Key       string // short name the signing page expands (docs/sign PRESETS)
}

// Catalog is offered by the watch command and in one-approval setup.
var Catalog = []Preset{
	{"Tengen challenges", "Someone challenges you to a game of Go", "gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3", "ChallengeCreated", "opponent", false, "tengen"},
	{"Crier inbox", "A realm puts a notice in your Crier inbox", "gno.land/r/g1ck7n9fkmt6mqgl9mvkudsc9lplt6jcx3taqjtn/crier/v3", "Noticed", "to", false, "crier"},
	{"Hearth positions", "Your perp position is closed or liquidated", "gno.land/r/g1rjw4nel8mu4x90nxe5prl78x04q64vs2ukfmmf/hearth/perp", "PositionClosed", "trader", false, "perp"},
	{"ArisanKu pot", "You win the pot in your savings circle", "gno.land/r/g19py87s5zn89dm6h2xy7q6la27ckza7f3jdw56y/arisanku/v2", "Drawn", "winner", false, "arisanku"},
	{"Pokes from friends", "A friend pokes you on Poke", "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/poke/v1", "Poked", "to", false, "poke"},
	{"Payments", "Any GRC20 token lands in your wallet", "gno.land/p/nt/grc20/v0", "Transfer", "to", true, "pay"},
}

// bellVersion is the N in a ".../bell/vN" path, or 0 when it isn't one.
func bellVersion(pkgPath string) int {
	i := strings.LastIndex(pkgPath, "/bell/v")
	if i < 0 {
		return 0
	}
	n, err := strconv.Atoi(pkgPath[i+len("/bell/v"):])
	if err != nil {
		return 0
	}
	return n
}

// CatalogFor is the catalog this realm version can watch.
func CatalogFor(cfg Config) []Preset {
	var out []Preset
	for _, p := range Catalog {
		if (!p.NeedsV2 || bellVersion(cfg.PkgPath) >= 2) && cfg.has(p.PkgPath) {
			out = append(out, p)
		}
	}
	return out
}

// AllowPreset is a realm that sends Bellcote notices, offered in setup.
type AllowPreset struct {
	Name  string
	Realm string
}

// AllowCatalog lists realms that integrate Bellcote. The example quest
// board lives next to the bell realm in the same namespace.
func AllowCatalog(cfg Config) []AllowPreset {
	v := bellVersion(cfg.PkgPath)
	if v == 0 {
		return nil
	}
	ns := cfg.PkgPath[:strings.LastIndex(cfg.PkgPath, "/bell/v")]
	quests := ns + "/questdemo/v" + strconv.Itoa(v)
	if !cfg.has(quests) {
		return nil
	}
	return []AllowPreset{{"Quest demo notices", quests}}
}

// watchParam packs a preset into the signing page's "w" field.
func watchParam(p Preset) string {
	return p.PkgPath + "|" + p.EventType + "|" + p.AttrKey + "|" + p.Name
}

// SetupLink opens the signing page to link a chat and, in the same
// approval, add every catalog watch and allow every catalog realm. The page
// lets the user untick any of them first. gnoweb's call form can't bundle
// calls, so without a signing page there is no setup link.
func SetupLink(cfg Config, code string) string {
	if cfg.SignURL == "" {
		return ""
	}
	// Short preset names keep the link under Discord's 512-character limit
	// for link buttons; the signing page expands them from its own copy of
	// the catalog. A preset without a key travels in full.
	kv := []string{"code", code, "exp", codeExp()}
	var keys []string
	for _, p := range CatalogFor(cfg) {
		if p.Key != "" {
			keys = append(keys, p.Key)
		} else {
			kv = append(kv, "w", watchParam(p))
		}
	}
	if len(keys) > 0 {
		kv = append(kv, "p", strings.Join(keys, ","))
	}
	for _, a := range AllowCatalog(cfg) {
		kv = append(kv, "a", a.Realm+"|"+a.Name)
	}
	return cfg.sign("setup", kv...)
}

// Suggest lists the catalog for a linked address, with one-approval links
// for each watch it doesn't have yet.
func Suggest(cfg Config, st *state.Store, addr string) alert.Message {
	have := map[string]bool{}
	for _, w := range st.WatchesOf(addr) {
		have[w.PkgPath+"|"+w.EventType+"|"+w.AttrKey] = true
	}
	m := alert.Message{
		Tone:    alert.Info,
		Icon:    "➕",
		Title:   "Watch an app",
		Context: "Apps on " + alert.Network(cfg.ChainID) + " that can alert you today",
		Body:    "None of these apps added anything for Bellcote: they already announce these events on chain. Pick one, approve once in Adena, and alerts start here.",
		Actions: Menu(true),
	}
	for _, p := range CatalogFor(cfg) {
		value := p.What
		if have[p.PkgPath+"|"+p.EventType+"|"+p.AttrKey] {
			value = "✓ Watching · " + value
		} else {
			m.Buttons = append(m.Buttons, alert.Button{
				Label: "✍️ " + p.Name,
				URL:   cfg.sign("watch", "pkg", p.PkgPath, "event", p.EventType, "attr", p.AttrKey),
			})
		}
		m.Fields = append(m.Fields, alert.Field{Name: p.Name + " · " + alert.ShortPkg(p.PkgPath), Value: value})
	}
	m.Buttons = append(m.Buttons, alert.Button{Label: "✍️ Another app", URL: cfg.sign("watch")})
	m.Footer = "A ✍️ button asks Adena to approve: in the Adena app on a phone, or the browser extension on a computer."
	return m
}

// WatchPath reads the realm a user typed after /watch: a path such as
// gno.land/r/nym-coogift777/coo, or a gnoweb link to it on gno.land or one
// of its testnets. It never fetches anything. A website that only uses a
// realm (coogift.app) isn't one, and the reply says where to find the path.
func WatchPath(arg string) (string, bool) {
	s := strings.TrimSpace(arg)
	if s == "" {
		return "", false
	}
	if i := strings.Index(s, "://"); i >= 0 {
		scheme := strings.ToLower(s[:i])
		if scheme != "https" && scheme != "http" {
			return "", false
		}
		rest := s[i+3:]
		slash := strings.IndexByte(rest, '/')
		if slash < 0 {
			return "", false
		}
		host := strings.ToLower(rest[:slash])
		if host != "gno.land" && !strings.HasSuffix(host, ".gno.land") {
			return "", false
		}
		s = "gno.land" + rest[slash:]
	} else if strings.HasPrefix(s, "/r/") || strings.HasPrefix(s, "/p/") {
		s = "gno.land" + s
	}
	// gnoweb adds ":page", "$help", "?query" and "#anchor" after the path.
	if i := strings.IndexAny(s, ":$?#"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimRight(s, "/")
	if !strings.HasPrefix(s, "gno.land/r/") && !strings.HasPrefix(s, "gno.land/p/") || len(s) > 256 {
		return "", false
	}
	parts := strings.Split(s, "/")
	if len(parts) < 4 {
		return "", false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
				return "", false
			}
		}
	}
	return s, true
}

// WatchRealm answers "/watch <realm>": one button to the signing page with
// that realm filled in, where the user picks one of its recent events.
func WatchRealm(cfg Config, arg string) alert.Message {
	path, ok := WatchPath(arg)
	if !ok {
		return alert.Message{
			Tone:    alert.Warning,
			Icon:    "🔎",
			Title:   "That isn't a realm path",
			Context: alert.Clean(arg, 80),
			Body:    "Send the realm's path or its gno.land link, like /watch gno.land/r/nym-coogift777/coo. A website such as coogift.app isn't one: open the app's page on gno.land, or ask its builder, and copy the path that starts with gno.land/r/.",
			Actions: Menu(true),
		}
	}
	return alert.Message{
		Tone:    alert.Info,
		Icon:    "➕",
		Title:   "Watch " + alert.ShortPkg(path),
		Context: path,
		Body:    "Tap below, pick one of its events, and choose whether to hear about every one or only those that name you. One approval in Adena.",
		Buttons: []alert.Button{{Label: "✍️ Pick an event", URL: cfg.sign("watch", "pkg", path)}},
		Actions: Menu(true),
		Footer:  "Only the path is sent to the signing page. Nothing is signed until you approve in Adena.",
	}
}

// pokeRealm is the demo app the bot can poke through. It sits next to the
// bell realm in the same namespace.
func pokeRealm(cfg Config) string {
	i := strings.LastIndex(cfg.PkgPath, "/bell/v")
	if i < 0 {
		return ""
	}
	return cfg.PkgPath[:i] + "/poke/v1"
}

// Poke answers "/poke <address> [message]": one button to the signing page
// with the friend and the message filled in. With nothing after it, it says
// how, and offers the empty form.
func Poke(cfg Config, arg string) alert.Message {
	m := alert.Message{Tone: alert.Info, Icon: "👉", Actions: Menu(true)}
	if pokeRealm(cfg) == "" || !cfg.has(pokeRealm(cfg)) {
		m.Title, m.Body = "Poke isn't on this network yet", "Try again later."
		return m
	}
	fields := strings.Fields(arg)
	if len(fields) == 0 || !alert.IsAddress(fields[0]) {
		m.Title = "Poke a friend"
		m.Body = "Send /poke and their address, then a message if you like:\n/poke g1… gm, your turn\n\nThey get it on Telegram or Discord if they watch their pokes."
		m.Buttons = []alert.Button{{Label: "✍️ Poke someone", URL: cfg.sign("poke")}, {Label: "✍️ Get my pokes", URL: cfg.sign("pokes")}}
		return m
	}
	to := fields[0]
	msg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(arg), to))
	if len(msg) > 100 {
		msg = msg[:100]
	}
	m.Title = "Poke " + alert.ShortAddr(to)
	m.Context = alert.Clean(msg, 100)
	m.Body = "Tap below and approve once in Adena."
	kv := []string{"to", to}
	if msg != "" {
		kv = append(kv, "msg", msg)
	}
	m.Buttons = []alert.Button{{Label: "✍️ Poke", URL: cfg.sign("poke", kv...)}}
	return m
}
