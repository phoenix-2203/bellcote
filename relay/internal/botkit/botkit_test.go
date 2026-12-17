package botkit

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/state"
)

const (
	bell  = "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v1"
	page  = "https://phoenix-2203.github.io/bellcote/"
	alice = "g1qzj82w9p6nmfz562llgsljd72w3hrk4car9x04"
)

func cfg(withPage bool) Config {
	c := Config{RealmURL: "https://onyx.testnets.gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v1", PkgPath: bell, ChainID: "onyx-1", RPC: "https://rpc.onyx.testnets.gno.land:443"}
	if withPage {
		c.SignURL = page
	}
	return c
}

func store(t *testing.T) *state.Store {
	t.Helper()
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func query(t *testing.T, link string) url.Values {
	t.Helper()
	if !strings.HasPrefix(link, page+"?") {
		t.Fatalf("not a signing-page link: %q", link)
	}
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query()
}

func TestLinkCardOffersOneApprovalSetup(t *testing.T) {
	st := store(t)
	m := StartLink(cfg(true), st, "tg:1", time.Now())
	if len(m.Buttons) != 2 || m.Buttons[0].Label != "Link and set up alerts" || m.Buttons[1].Label != "Link only" {
		t.Fatalf("buttons = %+v", m.Buttons)
	}
	u, _ := url.Parse(m.Buttons[0].URL)
	q := query(t, m.Buttons[0].URL)
	frag, _ := url.ParseQuery(u.Fragment)
	code := frag.Get("code")
	if q.Get("action") != "setup" || len(code) != 32 || q.Get("code") != "" || q.Get("hash") != "" {
		t.Fatalf("setup link must carry the code only after #: %s", m.Buttons[0].URL)
	}
	if tgt, ok := st.ClaimPending(alice, state.LinkHash(code, alice), time.Now()); !ok || tgt != "tg:1" {
		t.Fatal("the code in the setup link must be the pending one")
	}
	var keys []string
	for _, p := range CatalogFor(cfg(true)) {
		keys = append(keys, p.Key)
	}
	if q.Get("p") != strings.Join(keys, ",") || len(q["w"]) != 0 || len(q["a"]) != 1 {
		t.Fatalf("setup should name every catalog watch by key and allow the demo realm: %v", q)
	}
	if a := q.Get("a"); a != "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/questdemo/v1|Quest demo notices" {
		t.Errorf("allow = %q", a)
	}
	if !strings.Contains(m.Footer, "On a phone") || !strings.Contains(TerminalLink(cfg(true), code).Code, "'"+code+":YOURADDRESS' | shasum -a 256") {
		t.Errorf("the card should explain the phone step, and the terminal command should hash code and address: %q", m.Footer)
	}
	u2, _ := url.Parse(m.Buttons[1].URL)
	if q2 := query(t, m.Buttons[1].URL); q2.Get("action") != "link" || !strings.Contains(u2.Fragment, "code="+code) {
		t.Errorf("link-only = %s", m.Buttons[1].URL)
	}
}

func TestLinkCardWithoutPageFallsBackToGnoweb(t *testing.T) {
	m := LinkCode(cfg(false), strings.Repeat("ab", 16))
	if len(m.Buttons) != 1 || !strings.HasSuffix(m.Buttons[0].URL, "$help&func=LinkChannel") {
		t.Fatalf("gnoweb can't bundle calls, so only a link button: %+v", m.Buttons)
	}
}

func TestInbox(t *testing.T) {
	st := store(t)
	now := time.Date(2026, 12, 9, 21, 0, 0, 0, time.UTC)

	m := Inbox(cfg(true), st, alice, now)
	if !strings.Contains(m.Body, "Nothing yet") || len(m.Fields) != 0 {
		t.Fatalf("empty inbox = %+v", m)
	}

	st.AddRecent(alice, state.Recent{Key: "a", Kind: "watch", Title: "Challenge created", Context: "tengen/v3 · you're the opponent", Time: now.Add(-3 * time.Hour)})
	st.AddRecent(alice, state.Recent{Key: "b", Kind: "notice", NoticeID: 4, Title: "Quest claimed", Context: "From questdemo/v1", Time: now.Add(-10 * time.Minute)})
	st.AddRecent(alice, state.Recent{Key: "c", Kind: "notice", NoticeID: 5, Title: "Work approved", Context: "From questdemo/v1", Time: now.Add(-20 * time.Second)})

	m = Inbox(cfg(true), st, alice, now)
	if m.Context != "g1qzj82…r9x04 · 2 unread" {
		t.Errorf("context = %q", m.Context)
	}
	want := []string{"● Work approved|From questdemo/v1 · just now", "● Quest claimed|From questdemo/v1 · 10 min ago", "Challenge created|tengen/v3 · you're the opponent · 3 h ago"}
	for i, f := range m.Fields {
		if got := f.Name + "|" + f.Value; got != want[i] {
			t.Errorf("field %d = %q, want %q", i, got, want[i])
		}
	}
	q := query(t, m.Buttons[0].URL)
	if m.Buttons[0].Label != "✍️ Mark all 2 read" || q.Get("action") != "ack" || q.Get("ids") != "5,4" {
		t.Errorf("mark-all = %q %v", m.Buttons[0].Label, q)
	}

	st.MarkNoticeRead(alice, 5)
	m = Inbox(cfg(true), st, alice, now)
	if m.Fields[0].Name != "✓ Work approved" || m.Buttons[0].Label != "✍️ Mark as read" || query(t, m.Buttons[0].URL).Get("id") != "4" {
		t.Errorf("after one read: %q / %+v", m.Fields[0].Name, m.Buttons[0])
	}

	st.AddRecent(alice, state.Recent{Key: "d", Kind: "notice", NoticeID: 6, Title: "x", Time: now})
	if m := Inbox(cfg(false), st, alice, now); strings.Contains(m.Buttons[0].Label, "Mark all") {
		t.Error("without the signing page there's no bundled mark-all")
	}
}

func TestSuggestMarksWhatYouWatch(t *testing.T) {
	st := store(t)
	tengen := Catalog[0]
	st.PutWatch(state.Watch{ID: 1, Owner: alice, PkgPath: tengen.PkgPath, EventType: tengen.EventType, AttrKey: tengen.AttrKey})
	m := Suggest(cfg(true), st, alice)
	if len(m.Fields) != len(CatalogFor(cfg(true))) || !strings.HasPrefix(m.Fields[0].Value, "✓ Watching") {
		t.Fatalf("fields = %+v", m.Fields)
	}
	for _, b := range m.Buttons {
		if b.Label == "✍️ "+tengen.Name {
			t.Error("no button for a watch you already have")
		}
	}
	if len(m.Buttons) != len(CatalogFor(cfg(true))) { // three presets + "Another app"
		t.Fatalf("buttons = %+v", m.Buttons)
	}
	q := query(t, m.Buttons[0].URL)
	p := Catalog[1]
	if q.Get("action") != "watch" || q.Get("pkg") != p.PkgPath || q.Get("event") != p.EventType || q.Get("attr") != p.AttrKey {
		t.Errorf("preset link = %v", q)
	}
}

func TestCatalogIsValid(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Catalog {
		if !(strings.HasPrefix(p.PkgPath, "gno.land/r/") || p.NeedsV2 && strings.HasPrefix(p.PkgPath, "gno.land/p/")) || p.EventType == "" || p.AttrKey == "" || p.Name == "" || p.What == "" {
			t.Errorf("incomplete preset %+v", p)
		}
		if len(p.Name) > 30 {
			t.Errorf("%q is too long for a button", p.Name)
		}
		if strings.ContainsAny(p.PkgPath+p.EventType+p.AttrKey+p.Name, "|") {
			t.Errorf("%q can't contain the field separator", p.Name)
		}
		if seen[p.PkgPath+p.EventType] {
			t.Errorf("duplicate preset %+v", p)
		}
		seen[p.PkgPath+p.EventType] = true
	}
	if AllowCatalog(Config{PkgPath: "gno.land/r/x/other"}) != nil {
		t.Error("the demo realm is only offered next to bell/v1")
	}
}

func TestMenus(t *testing.T) {
	cmds := func(as []alert.CommandButton) (out []string) {
		for _, a := range as {
			out = append(out, a.Command)
		}
		return
	}
	if got := strings.Join(cmds(Menu(false)), ","); got != "link,help" {
		t.Errorf("unlinked menu = %s", got)
	}
	if got := strings.Join(cmds(Menu(true)), ","); got != "inbox,watch,status,watches,unmute,stop" {
		t.Errorf("linked menu = %s", got)
	}
}

func TestMuteFlow(t *testing.T) {
	st := store(t)
	now := time.Now()
	st.RememberSource("k1", "gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3")

	rows, note, ok := HandleMute(st, "tg:1", "mute:k1", now)
	if !ok || note != "Mute tengen/v3 for how long?" || len(rows) != 2 || len(rows[0]) != len(MuteChoices) || rows[1][0].Data != "mc:k1" {
		t.Fatalf("ask = %v %q %+v", ok, note, rows)
	}
	for _, c := range MuteChoices {
		st2 := store(t)
		_, note, ok := HandleMute(st2, "tg:1", "mf:k1:"+c.Code, now)
		if !ok || !st2.IsMuted("tg:1", "k1", now.Add(c.D-time.Second)) || st2.IsMuted("tg:1", "k1", now.Add(c.D)) {
			t.Errorf("%s: mute should last exactly %s (%q)", c.Code, c.D, note)
		}
	}
	if rows, _, ok := HandleMute(st, "tg:1", "mc:k1", now); !ok || rows[0][0].Data != "mute:k1" || st.IsMuted("tg:1", "k1", now) {
		t.Error("cancel should restore the mute button without muting")
	}
	HandleMute(st, "tg:1", "mf:k1:1h", now)
	if rows, _, _ := HandleMute(st, "tg:1", "unmute:k1", now); rows[0][0].Label != "🔕 Mute tengen/v3" || st.IsMuted("tg:1", "k1", now) {
		t.Error("unmute should lift the mute")
	}
	for _, bad := range []string{"", "mute:", "mf:k1:2y", "mf::1h", "cmd:status", "nonsense", "unmute"} {
		if _, _, ok := HandleMute(st, "tg:1", bad, now); ok {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if !OwnsData("mf:k1:1d", "k1") || OwnsData("mf:k10:1d", "k1") || OwnsData("cmd:status", "k1") {
		t.Error("OwnsData must match a key exactly")
	}
}

func TestV2CatalogAddsPaymentsAndDemo(t *testing.T) {
	c := cfg(true)
	c.PkgPath = strings.Replace(bell, "/bell/v1", "/bell/v2", 1)
	v1, v2 := CatalogFor(cfg(true)), CatalogFor(c)
	if len(v2) != len(v1)+1 || v2[len(v2)-1].PkgPath != "gno.land/p/nt/grc20/v0" {
		t.Fatalf("v2 catalog = %+v", v2)
	}
	for _, p := range v1 {
		if p.NeedsV2 {
			t.Fatalf("v1 offered %s", p.Name)
		}
	}
	if a := AllowCatalog(c); len(a) != 1 || !strings.HasSuffix(a[0].Realm, "/questdemo/v2") {
		t.Fatalf("allow = %+v", a)
	}
	if a := AllowCatalog(Config{PkgPath: "gno.land/r/x/other"}); a != nil {
		t.Fatalf("non-bell path got %+v", a)
	}
}

func TestSampleAlertIsMarkedAndOpensTengen(t *testing.T) {
	m := SampleAlert(cfg(true))
	if !strings.Contains(m.Context, "Sample") || !strings.Contains(m.Footer, "sample") {
		t.Fatalf("sample not marked: %+v", m)
	}
	if len(m.Buttons) != 1 || !strings.HasSuffix(m.Buttons[0].URL, "/tengen/v3") || !strings.HasPrefix(m.Buttons[0].URL, "https://") {
		t.Fatalf("buttons = %+v", m.Buttons)
	}
	if len(SampleAlert(Config{}).Buttons) != 0 {
		t.Fatal("no realm URL should mean no button")
	}
}

func TestLinkMessageIsShortAndTerminalIsOnRequest(t *testing.T) {
	st := store(t)
	m := StartLink(cfg(true), st, "tg:1", time.Now())
	if m.Code != "" || strings.Contains(m.Body, "gnokey") || len(strings.Fields(m.Body)) > 30 {
		t.Fatalf("link message should be short with no command: %+v", m)
	}
	if len(m.Actions) != 1 || m.Actions[0].Label != "Use the terminal" {
		t.Fatalf("actions = %+v", m.Actions)
	}
	code, ok := TerminalCode(m.Actions[0].Command)
	if !ok {
		t.Fatalf("command %q carries no code", m.Actions[0].Command)
	}
	tm := TerminalLink(cfg(true), code)
	if !strings.Contains(tm.Code, "-func LinkChannel") || !strings.Contains(tm.Code, code+":YOURADDRESS") {
		t.Fatalf("terminal command = %q", tm.Code)
	}
	for _, bad := range []string{"term:", "term:xyz", "term:" + strings.Repeat("g", 32)} {
		if _, ok := TerminalCode(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSetupLinkFitsDiscordButtons(t *testing.T) {
	c := cfg(true)
	c.PkgPath = strings.Replace(bell, "/bell/v1", "/bell/v2", 1)
	c.SignURL = "https://phoenix-2203.github.io/bellcote/sign/"
	if u := SetupLink(c, strings.Repeat("a", 32)); len(u) > 512 {
		t.Fatalf("setup link is %d characters; Discord refuses link buttons over 512: %s", len(u), u)
	}
	for _, p := range Catalog {
		if p.Key == "" {
			t.Errorf("%s has no key, so it travels in full", p.Name)
		}
	}
}

func TestCatalogOffersOnlyDeployedApps(t *testing.T) {
	deployed := map[string]bool{"gno.land/p/nt/grc20/v0": true}
	cfg := Config{PkgPath: "gno.land/r/g1x/bell/v2", ChainID: "gnoland-1", SignURL: "https://x.test/sign/?net=gnoland-1",
		Exists: func(p string) bool { return deployed[p] }}
	got := CatalogFor(cfg)
	if len(got) != 1 || got[0].Key != "pay" {
		t.Fatalf("catalog = %+v, want only payments", got)
	}
	if AllowCatalog(cfg) != nil {
		t.Error("questdemo isn't deployed, so setup shouldn't offer it")
	}
	deployed["gno.land/r/g1x/questdemo/v2"] = true
	if a := AllowCatalog(cfg); len(a) != 1 {
		t.Errorf("allow catalog = %+v once questdemo is deployed", a)
	}
	link := SetupLink(cfg, "abc")
	if !strings.HasPrefix(link, "https://x.test/sign/?net=gnoland-1&") || !strings.Contains(link, "action=setup") || !strings.Contains(link, "p=pay") {
		t.Errorf("setup link = %q", link)
	}
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	if m := Suggest(cfg, st, "g1user"); m.Context != "Apps on Gno.land that can alert you today" {
		t.Errorf("context = %q", m.Context)
	}
}

func TestWebhookCommand(t *testing.T) {
	st := store(t)
	c := Commands{Link: "/start", Webhook: "/webhook"}
	if m, _ := Webhook(c, st, "tg:1", "https://hooks.slack.com/services/T/B/x", false); m.Title != "This chat isn't linked yet" {
		t.Errorf("an unlinked chat can't add one: %q", m.Title)
	}
	st.Link("tg:1", "g1abc")
	if m, changed := Webhook(c, st, "tg:1", "", true); changed || m.Title != "No webhook yet" || !strings.Contains(m.Body, "/webhook") {
		t.Errorf("empty: %+v", m)
	}
	m, changed := Webhook(c, st, "tg:1", "https://hooks.slack.com/services/T/B/secret", true)
	if !changed || m.Title != "Webhook on" || !strings.Contains(m.Body, "Slack") || strings.Contains(m.Context+m.Body, "secret") {
		t.Errorf("set: %+v", m)
	}
	if st.Webhook("tg:1") != "https://hooks.slack.com/services/T/B/secret" {
		t.Error("not stored")
	}
	if m, changed := Webhook(c, st, "tg:1", "http://10.0.0.1/x", true); changed || m.Title != "That URL can't be used" {
		t.Errorf("bad URL: %+v", m)
	}
	if st.Webhook("tg:1") == "" {
		t.Error("a refused URL must not replace the working one")
	}
	if _, changed := Webhook(c, st, "tg:1", "off", true); !changed || st.Webhook("tg:1") != "" {
		t.Error("off should remove it")
	}
	Webhook(c, st, "tg:1", "https://example.com/h", true)
	st.Unlink("tg:1")
	if st.Webhook("tg:1") != "" {
		t.Error("unlinking a chat removes its webhook")
	}
}

func TestIsHash(t *testing.T) {
	if !isHash("0123456789abcdef0123456789abcdef") || isHash("true") || isHash("0123456789ABCDEF0123456789ABCDEF") {
		t.Error("isHash should accept only 32 lowercase hex digits")
	}
}

func TestWatchPathReadsPathsAndGnowebLinks(t *testing.T) {
	const coo = "gno.land/r/nym-coogift777/coo"
	good := map[string]string{
		coo:                                     coo,
		"  " + coo + "/ ":                       coo,
		"https://gno.land/r/nym-coogift777/coo": coo,
		"https://gno.land/r/nym-coogift777/coo:12":        coo,
		"https://gno.land/r/nym-coogift777/coo$help":      coo,
		"https://gno.land/r/nym-finney001/day100?x=1#top": "gno.land/r/nym-finney001/day100",
		"https://onyx.testnets.gno.land/r/g1abc/bell/v4":  "gno.land/r/g1abc/bell/v4",
		"/r/nym-coogift777/coo":                           coo,
		"gno.land/p/nt/grc20/v0":                          "gno.land/p/nt/grc20/v0",
	}
	for in, want := range good {
		if got, ok := WatchPath(in); !ok || got != want {
			t.Errorf("WatchPath(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{
		"", "https://coogift.app/", "coogift.app", "https://evil.example/r/x/y",
		"https://gno.land.evil.example/r/x/y", "ftp://gno.land/r/x/y", "gno.land/r/x",
		"gno.land/r/../x", "gno.land/r//x", "gno.land/r/X/Y", "gno.land/r/a b/c", "javascript:alert(1)",
	} {
		if got, ok := WatchPath(bad); ok {
			t.Errorf("WatchPath(%q) should be refused, got %q", bad, got)
		}
	}
}

func TestWatchRealmLinksToTheForm(t *testing.T) {
	cfg := Config{SignURL: "https://bellcote.vercel.app/sign/", RealmURL: "https://gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"}
	m := WatchRealm(cfg, "https://gno.land/r/nym-coogift777/coo")
	if len(m.Buttons) != 1 || !strings.Contains(m.Buttons[0].URL, "action=watch") || !strings.Contains(m.Buttons[0].URL, "pkg=gno.land%2Fr%2Fnym-coogift777%2Fcoo") {
		t.Fatalf("want one watch button for coo, got %+v", m.Buttons)
	}
	if m := WatchRealm(cfg, "https://coogift.app/"); len(m.Buttons) != 0 || !strings.Contains(m.Body, "gno.land/r/") {
		t.Errorf("a website should get guidance, not a button: %+v", m)
	}
}

func TestPokeCommand(t *testing.T) {
	cfg := Config{SignURL: "https://bellcote.vercel.app/sign/", RealmURL: "https://gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4", PkgPath: "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/bell/v4"}
	m := Poke(cfg, "g1yn263e9wnkd2gcr0szz0tvk8ky6uln6sfzj3lk gm gm, its gno-ing time!")
	if len(m.Buttons) != 1 || !strings.Contains(m.Buttons[0].URL, "action=poke") || !strings.Contains(m.Buttons[0].URL, "to=g1yn263e9wnkd2gcr0szz0tvk8ky6uln6sfzj3lk") || !strings.Contains(m.Buttons[0].URL, "msg=gm+gm%2C+its+gno-ing+time%21") && !strings.Contains(m.Buttons[0].URL, "msg=gm%20gm%2C%20its%20gno-ing%20time%21") {
		t.Fatalf("poke button = %+v", m.Buttons)
	}
	if m := Poke(cfg, ""); len(m.Buttons) != 2 || m.Title != "Poke a friend" {
		t.Errorf("empty /poke should explain and offer the form: %+v", m)
	}
	if m := Poke(cfg, "bob hi"); m.Title != "Poke a friend" {
		t.Errorf("a bad address should explain: %+v", m)
	}
}
