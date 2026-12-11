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
	kv := []string{"code", code}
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
