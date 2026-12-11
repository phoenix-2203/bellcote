package alert

import "testing"

func TestHumanize(t *testing.T) {
	for in, want := range map[string]string{
		"ChallengeCreated":   "Challenge created",
		"MilestoneApproved":  "Milestone approved",
		"milestone_approved": "Milestone approved",
		"NFTMinted":          "NFT minted",
		"Transfer":           "Transfer",
		"GRC20Transfer":      "GRC20 transfer",
		"x":                  "X",
		"id":                 "ID",
		"pnl":                "PNL",
		"audit_id":           "Audit ID",
	} {
		if got := Humanize(in); got != want {
			t.Errorf("Humanize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShortPkg(t *testing.T) {
	for in, want := range map[string]string{
		"gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3": "tengen/v3",
		"gno.land/r/demo/boards": "demo/boards",
		"gno.land/p/demo/grc20":  "demo/grc20",
	} {
		if got := ShortPkg(in); got != want {
			t.Errorf("ShortPkg(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShortAddr(t *testing.T) {
	if got := ShortAddr("g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5"); got != "g1vnnne…a2cp5" {
		t.Errorf("got %q", got)
	}
	if got := ShortAddr("not an address"); got != "not an address" {
		t.Errorf("got %q", got)
	}
}

func TestThousandsNetworkKey(t *testing.T) {
	if got := Thousands(1739909); got != "1,739,909" {
		t.Errorf("Thousands = %q", got)
	}
	if got := Thousands(999); got != "999" {
		t.Errorf("Thousands = %q", got)
	}
	if got := Network("onyx-1"); got != "Onyx" {
		t.Errorf("Network = %q", got)
	}
	if k := KeyFor("gno.land/r/x/tengen/v3"); len(k) != 12 || k != KeyFor("gno.land/r/x/tengen/v3") {
		t.Errorf("KeyFor = %q", k)
	}
}

func TestPlain(t *testing.T) {
	m := Message{Title: "Challenge created", Context: "tengen/v3", Fields: []Field{{Name: "Game", Value: "23"}}, Footer: "Onyx · block 1"}
	want := "🔔 Challenge created\ntengen/v3\n\nGame: 23\n\nOnyx · block 1"
	if got := m.Plain(); got != want {
		t.Errorf("Plain =\n%s\nwant\n%s", got, want)
	}
}

func TestSignLink(t *testing.T) {
	page := "https://phoenix-2203.github.io/bellcote/"
	realm := "https://onyx.testnets.gno.land/r/g1demo/bell/v1"
	if got := SignLink(page, realm, "setup", "code", "c0de", "w", "x"); got != page+"?action=setup&w=x#code=c0de" {
		t.Errorf("secrets go after #: %q", got)
	}
	if got := SignLink(page, realm, "watch", "pkg", "gno.land/r/x/y"); got != page+"?action=watch&pkg=gno.land%2Fr%2Fx%2Fy" {
		t.Errorf("page link = %q", got)
	}
	if got := SignLink("", realm, "link", "code", "c0de"); got != realm+"$help&func=LinkChannel" {
		t.Errorf("fallback must not leak the code = %q", got)
	}
	if got := SignLink("", realm, "ack", "id", "7"); got != realm+"$help&func=Ack&id=7" {
		t.Errorf("fallback = %q", got)
	}
}

func TestAmount(t *testing.T) {
	for _, c := range []struct {
		v    string
		d    int
		want string
	}{
		{"102000000", 6, "102"}, {"1234500", 6, "1.2345"}, {"1000", 6, "0.001"}, {"5", 0, "5"},
		{"1234567", 0, "1,234,567"}, {"0", 6, "0"}, {"123456789012345678901234", 18, "123,456.789012345678901234"},
		{"-2500", 2, "-25"}, {"12a", 2, "12a"},
	} {
		if got := Amount(c.v, c.d); got != c.want {
			t.Errorf("Amount(%q, %d) = %q, want %q", c.v, c.d, got, c.want)
		}
	}
}
