package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/indexer"
	"bellcote/relay/internal/state"
)

const (
	bellPkg   = "gno.land/r/g1demo/bell/v0"
	tallypact = "gno.land/r/g1cslle2flqyvf0vk30l4jqlrz8zzn3xf3f5kwc9/tallypact"
	recipient = "g1trngzkusd962v9feuq83axgd09n48g0kvu0z5y" // from the real Onyx tx
	alice     = "g1v9kxjcm9ta047h6lta047h6lta047h6l43dz7h"
)

type sent struct {
	chat string
	text string
	msg  alert.Message
}

type recorder struct{ msgs []sent }

func (r *recorder) Send(chat string, m alert.Message) {
	r.msgs = append(r.msgs, sent{chat, m.Plain(), m})
}

func setup(t *testing.T) (*Engine, *state.Store, *recorder) {
	t.Helper()
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	e := New(Config{BellPkg: bellPkg, GnowebURL: "https://onyx.testnets.gno.land", MaxAlertAge: 100}, st, rec)
	return e, st, rec
}

// bellTx builds a transaction carrying one Bellcote event, in the indexer's shape.
func bellTx(hash string, height int64, typ string, kv ...string) indexer.Tx {
	ev := indexer.Event{Typename: "GnoEvent", Type: typ, PkgPath: bellPkg}
	for i := 0; i+1 < len(kv); i += 2 {
		ev.Attrs = append(ev.Attrs, indexer.Attr{Key: kv[i], Value: kv[i+1]})
	}
	tx := indexer.Tx{Hash: hash, Height: height}
	tx.Response.Events = []indexer.Event{{Typename: "StorageDepositEvent"}, ev}
	return tx
}

const tengen = "gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3"

// gnoTx builds a transaction carrying one event from any realm.
func gnoTx(hash string, height int64, pkg, typ string, kv ...string) indexer.Tx {
	tx := bellTx(hash, height, typ, kv...)
	tx.Response.Events[1].PkgPath = pkg
	return tx
}

// realTallypactTx loads the real MilestoneApproved transaction captured from Onyx.
func realTallypactTx(t *testing.T) indexer.Tx {
	t.Helper()
	b, err := os.ReadFile("../indexer/testdata/range_tallypact.json")
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Data struct {
			GetTransactions []indexer.Tx `json:"getTransactions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatal(err)
	}
	return env.Data.GetTransactions[0]
}

func TestZeroIntegrationWatchOnRealEvent(t *testing.T) {
	e, st, rec := setup(t)
	tx := realTallypactTx(t)
	head := tx.Height

	st.Link("tg:111", recipient)
	st.Link("dc:222", alice)
	// The recipient watches only events about them; alice watches every approval.
	e.HandleTx(bellTx("w1", head-5, "WatchAdded", "id", "1", "owner", recipient, "pkg_path", tallypact, "event_type", "MilestoneApproved", "attr_key", "recipient"), head)
	e.HandleTx(bellTx("w2", head-4, "WatchAdded", "id", "2", "owner", alice, "pkg_path", tallypact, "event_type", "MilestoneApproved", "attr_key", ""), head)
	e.HandleTx(bellTx("w3", head-3, "WatchAdded", "id", "3", "owner", alice, "pkg_path", tallypact, "event_type", "MilestoneApproved", "attr_key", "recipient"), head)

	e.HandleTx(tx, head)

	if len(rec.msgs) != 2 {
		t.Fatalf("want 2 messages (recipient + alice's catch-all), got %d: %+v", len(rec.msgs), rec.msgs)
	}
	if rec.msgs[0].chat != "tg:111" || rec.msgs[0].msg.Title != "Tallypact · Milestone approved" || !strings.Contains(rec.msgs[0].text, "Amount ugnot: 1000000") {
		t.Errorf("unexpected recipient message: %+v", rec.msgs[0])
	}
	if !strings.Contains(rec.msgs[0].text, "https://onyx.testnets.gno.land/r/g1cslle2flqyvf0vk30l4jqlrz8zzn3xf3f5kwc9/tallypact") {
		t.Errorf("message should link to the realm on gnoweb: %q", rec.msgs[0].text)
	}
	if rec.msgs[1].chat != "dc:222" {
		t.Errorf("second message should go to alice: %+v", rec.msgs[1])
	}
	if st.Cursor() != tx.Height {
		t.Errorf("cursor = %d, want %d", st.Cursor(), tx.Height)
	}
}

func TestReplaySendsOnce(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	n := bellTx("n1", 1000, "Notice", "id", "1", "to", alice, "from", "gno.land/r/acme/quests", "kind", "claim", "title", "Your quest #12 was claimed", "link", "/r/acme/quests:12")
	e.HandleTx(n, 1000)
	e.HandleTx(n, 1000) // catch-up replays the same block after a reconnect
	if len(rec.msgs) != 1 {
		t.Fatalf("want 1 message after replay, got %d", len(rec.msgs))
	}
	want := "✉️ acme/quests · Your quest #12 was claimed\nNotice #1. Open the app to act on it.\n\n" +
		"Open acme/quests: https://onyx.testnets.gno.land/r/acme/quests:12\n" +
		"Mark read: https://onyx.testnets.gno.land/r/g1demo/bell/v0$help&func=Ack&id=1\n" +
		"Inbox: https://onyx.testnets.gno.land/r/g1demo/bell/v0:u/" + alice
	if rec.msgs[0].text != want {
		t.Errorf("text = %q\nwant  %q", rec.msgs[0].text, want)
	}
}

func TestStaleEventsUpdateStateButDoNotAlert(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	head := int64(10_000)
	e.HandleTx(bellTx("w", 100, "WatchAdded", "id", "9", "owner", alice, "pkg_path", tallypact, "event_type", "X", "attr_key", ""), head)
	e.HandleTx(bellTx("n", 200, "Notice", "id", "1", "to", alice, "from", "gno.land/r/a/b", "kind", "k", "title", "old news", "link", ""), head)
	if len(rec.msgs) != 0 {
		t.Fatalf("stale events must not alert: %+v", rec.msgs)
	}
	if len(st.WatchesOf(alice)) != 1 {
		t.Error("stale WatchAdded must still be applied")
	}
}

func TestLinkFlow(t *testing.T) {
	e, st, rec := setup(t)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	e.SetClock(func() time.Time { return now })
	code := strings.Repeat("c0", 16)
	st.AddPending(code, "tg:555", now.Add(30*time.Minute))
	hash := state.LinkHash(code, alice)

	// Front-running: an attacker copies alice's hash from the mempool and
	// gets their own LinkChannel in first. The hash is bound to alice's
	// address, so it matches nothing for the attacker.
	e.HandleTx(bellTx("l0", 49, "ChannelLinkRequested", "user", "g1attacker", "code_hash", hash), 49)
	if _, ok := st.AddressOf("tg:555"); ok || len(rec.msgs) != 0 {
		t.Fatal("a copied hash must not link the chat to the attacker")
	}

	e.HandleTx(bellTx("l1", 50, "ChannelLinkRequested", "user", alice, "code_hash", hash), 50)
	if a, ok := st.AddressOf("tg:555"); !ok || a != alice {
		t.Fatalf("chat should be linked to alice")
	}
	if len(rec.msgs) != 1 || rec.msgs[0].msg.Title != "Chat linked" || !strings.Contains(rec.msgs[0].text, "Address: "+alice) {
		t.Fatalf("expected a confirmation, got %+v", rec.msgs)
	}
	if !strings.Contains(rec.msgs[0].text, "/r/g1demo/bell/v0:u/"+alice) {
		t.Errorf("confirmation should link to the inbox: %q", rec.msgs[0].text)
	}

	// The code works once.
	e.HandleTx(bellTx("l2", 51, "ChannelLinkRequested", "user", alice, "code_hash", hash), 51)
	if len(rec.msgs) != 1 {
		t.Fatal("a used code must not confirm twice")
	}
	// A hash of the bare code (the old scheme) is no longer accepted.
	st.AddPending(code, "tg:556", now.Add(30*time.Minute))
	sum := sha256.Sum256([]byte(code))
	e.HandleTx(bellTx("l3", 52, "ChannelLinkRequested", "user", "g1attacker", "code_hash", hex.EncodeToString(sum[:])), 52)
	if _, ok := st.AddressOf("tg:556"); ok {
		t.Fatal("an address-free hash must not link")
	}

	e.HandleTx(bellTx("u1", 53, "ChannelUnlinked", "user", alice), 53)
	if _, ok := st.AddressOf("tg:555"); ok {
		t.Fatal("on-chain Unlink must remove the chat")
	}
}

func TestWatchRemovedStopsAlerts(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:1", alice)
	e.HandleTx(bellTx("a", 10, "WatchAdded", "id", "4", "owner", alice, "pkg_path", "gno.land/r/x/y", "event_type", "E", "attr_key", ""), 10)
	e.HandleTx(bellTx("r", 11, "WatchRemoved", "id", "4", "owner", alice), 11)
	tx := indexer.Tx{Hash: "z", Height: 12}
	tx.Response.Events = []indexer.Event{{Typename: "GnoEvent", Type: "E", PkgPath: "gno.land/r/x/y"}}
	e.HandleTx(tx, 12)
	if len(rec.msgs) != 0 {
		t.Fatalf("removed watch still alerted: %+v", rec.msgs)
	}
}

func TestMessagesAreCleaned(t *testing.T) {
	if got := alert.Clean("a\nb\x00c", 10); got != "a b c" {
		t.Errorf("clean = %q", got)
	}
	if got := alert.Clean(strings.Repeat("x", 20), 5); got != "xxxx…" {
		t.Errorf("clean = %q", got)
	}
	e, _, _ := setup(t)
	if e.absLink("javascript:alert(1)") != "" || e.absLink("//evil") != "" {
		t.Error("unsafe links must be dropped")
	}
}

func TestWatchAlertReadsWell(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "4", "owner", alice, "pkg_path", tengen, "event_type", "ChallengeCreated", "attr_key", "opponent"), 1000)
	e.HandleTx(gnoTx("c1", 1000, tengen, "ChallengeCreated", "gameID", "23", "creator", "g1xh3nhsgp2w5cm6y5hddqwjkhqme3sqdny8d6al", "size", "9", "opponent", alice), 1000)

	if len(rec.msgs) != 1 {
		t.Fatalf("want 1 alert, got %d", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if m.Title != "Tengen · You were challenged" || m.Context != "g1xh3nh…8d6al wants a 9×9 game. You're the opponent." {
		t.Errorf("title/context = %q / %q", m.Title, m.Context)
	}
	want := []alert.Field{{Name: "Game", Value: "#23"}, {Name: "Block", Value: "1,000"}}
	if fmt.Sprint(m.Fields) != fmt.Sprint(want) {
		t.Errorf("fields = %+v\nwant %+v", m.Fields, want)
	}
	if m.Footer != "" || m.Icon != "♟️" {
		t.Errorf("footer/icon = %q / %q", m.Footer, m.Icon)
	}
	if len(m.Buttons) == 0 || m.Buttons[0].Label != "Open Tengen" {
		t.Errorf("buttons = %+v", m.Buttons)
	}
	if m.MuteKey != alert.KeyFor(tengen) {
		t.Errorf("mute key = %q", m.MuteKey)
	}
}

func TestMutedSourceIsSkipped(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	st.Link("dc:222", alice)
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "4", "owner", alice, "pkg_path", tengen, "event_type", "ChallengeCreated", "attr_key", "opponent"), 1000)
	st.MuteSource("tg:111", alert.KeyFor(tengen), time.Now().Add(time.Hour))

	e.HandleTx(gnoTx("c1", 1000, tengen, "ChallengeCreated", "gameID", "23", "opponent", alice), 1000)
	if len(rec.msgs) != 1 || rec.msgs[0].chat != "dc:222" {
		t.Fatalf("only the unmuted chat should get the alert: %+v", rec.msgs)
	}
}

func TestInboxRecordsAlertsAndReadReceipts(t *testing.T) {
	e, st, _ := setup(t)
	st.Link("tg:111", alice)
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "4", "owner", alice, "pkg_path", tengen, "event_type", "ChallengeCreated", "attr_key", "opponent"), 1000)
	e.HandleTx(gnoTx("c1", 995, tengen, "ChallengeCreated", "gameID", "23", "opponent", alice), 1000)
	e.HandleTx(bellTx("n1", 1000, "Notice", "id", "7", "to", alice, "from", "gno.land/r/acme/quests", "kind", "claim", "title", "Your quest was claimed", "link", ""), 1000)
	e.HandleTx(bellTx("n1", 1000, "Notice", "id", "7", "to", alice, "from", "gno.land/r/acme/quests", "kind", "claim", "title", "Your quest was claimed", "link", ""), 1000)

	got := st.RecentOf(alice)
	if len(got) != 2 || got[0].Kind != "notice" || got[0].NoticeID != 7 || got[1].Title != "Tengen · You were challenged" || got[1].Source != tengen {
		t.Fatalf("inbox = %+v", got)
	}
	e.HandleTx(bellTx("r1", 1001, "NoticeRead", "id", "7", "to", alice, "from", "gno.land/r/acme/quests"), 1001)
	if !st.RecentOf(alice)[0].Read {
		t.Fatal("a NoticeRead event should mark the notice read")
	}

	// Alerts seen while catching up after downtime still reach the inbox,
	// even though they don't ring.
	e.HandleTx(gnoTx("c2", 10, tengen, "ChallengeCreated", "gameID", "24", "opponent", alice), 5000)
	if len(st.RecentOf(alice)) != 3 {
		t.Fatal("stale events should still be kept in the inbox")
	}
}

func TestCrierNoticesAreDelivered(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	crier := "gno.land/r/g1ck7n9fkmt6mqgl9mvkudsc9lplt6jcx3taqjtn/crier/v3"
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "9", "owner", alice, "pkg_path", crier, "event_type", "Noticed", "attr_key", "to"), 1000)
	// The real shape of Crier's event, as emitted by crier/v3.
	e.HandleTx(gnoTx("n1", 1000, crier, "Noticed", "id", "14", "to", alice, "from", "gno.land/r/g1ck7n9fkmt6mqgl9mvkudsc9lplt6jcx3taqjtn/questboard/v3", "kind", "action"), 1000)
	if len(rec.msgs) != 1 {
		t.Fatalf("want one alert, got %d", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if m.Title != "Crier · New notice in your Crier inbox" || m.Context != "questboard left you a notice (action)." {
		t.Errorf("title/context = %q / %q", m.Title, m.Context)
	}
	if fmt.Sprint(m.Fields) != fmt.Sprint([]alert.Field{{Name: "Block", Value: "1,000"}}) {
		t.Errorf("fields = %+v", m.Fields)
	}
	if m.Buttons[0].Label != "Open Crier inbox" || m.Buttons[0].URL != "https://onyx.testnets.gno.land/r/g1ck7n9fkmt6mqgl9mvkudsc9lplt6jcx3taqjtn/crier/v3:inbox/"+alice {
		t.Errorf("open button = %+v", m.Buttons[0])
	}
}

func TestArisanKuPotWin(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	ak := "gno.land/r/g19py87s5zn89dm6h2xy7q6la27ckza7f3jdw56y/arisanku/v2"
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "5", "owner", alice, "pkg_path", ak, "event_type", "Drawn", "attr_key", "winner"), 1000)
	e.HandleTx(gnoTx("d1", 1000, ak, "Drawn", "id", "2", "round", "1", "winner", alice, "pot", "200000"), 1000)
	if len(rec.msgs) != 1 || rec.msgs[0].msg.Title != "Arisanku · You won the pot" || rec.msgs[0].msg.Context != "Your savings circle drew you this round." {
		t.Fatalf("alert = %+v", rec.msgs)
	}
	if m := rec.msgs[0].msg; m.Buttons[0].Label != "Open Arisanku" {
		t.Errorf("buttons = %+v", m.Buttons)
	}
}

func TestPaymentAlertNamesTheToken(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	grc20 := "gno.land/p/nt/grc20/v0"
	husd := "gno.land/r/g1rjw4nel8mu4x90nxe5prl78x04q64vs2ukfmmf/hearth/husd"
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "6", "owner", alice, "pkg_path", grc20, "event_type", "Transfer", "attr_key", "to"), 1000)
	// The real shape of a GRC20 transfer on Onyx.
	e.HandleTx(gnoTx("t1", 1000, grc20, "Transfer", "token", husd+".HUSD.0000000", "from", recipient, "to", alice, "value", "102000000"), 1000)
	e.HandleTx(gnoTx("t2", 1001, grc20, "Transfer", "token", husd+".HUSD.0000000", "from", alice, "to", recipient, "value", "5"), 1001)
	if len(rec.msgs) != 1 {
		t.Fatalf("only the incoming transfer should ring, got %d", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if m.Title != "husd · HUSD received" || !strings.HasPrefix(m.Context, "From g1") {
		t.Errorf("title/context = %q / %q", m.Title, m.Context)
	}
	if m.Fields[0].Value != "102,000,000 base units" {
		t.Errorf("without decimals, amount = %q", m.Fields[0].Value)
	}
	if tok := m.Fields[1]; tok.Name != "Token" || tok.Value != "g1rjw4n…kfmmf/hearth/husd" {
		t.Errorf("token field = %+v", tok)
	}
	if m.Buttons[0].Label != "Open husd" || m.MuteName != "husd" || m.Buttons[0].URL != "https://onyx.testnets.gno.land"+strings.TrimPrefix(husd, "gno.land") {
		t.Errorf("open button = %+v", m.Buttons[0])
	}
}

func TestWugnotPaymentIsInUgnot(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	grc20 := "gno.land/p/nt/grc20/v0"
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "6", "owner", alice, "pkg_path", grc20, "event_type", "Transfer", "attr_key", "to"), 1000)
	// Captured from Onyx, block 1753986.
	e.HandleTx(gnoTx("t1", 1000, grc20, "Transfer", "token", "gno.land/r/gnoland/wugnot.wugnot.0000000", "from", recipient, "to", alice, "value", "1000"), 1000)
	if len(rec.msgs) != 1 {
		t.Fatalf("got %d messages", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if m.Title != "wugnot · Payment received" || m.Fields[0].Value != "0.001 GNOT" || m.Buttons[0].Label != "Open wugnot" || m.MuteName != "wugnot" {
		t.Errorf("title %q, amount %q, button %q, mute %q", m.Title, m.Fields[0].Value, m.Buttons[0].Label, m.MuteName)
	}
}

func TestDismissAndClearUpdateTheInbox(t *testing.T) {
	e, st, _ := setup(t)
	st.Link("tg:111", alice)
	for i, h := range []string{"n1", "n2", "n3"} {
		e.HandleTx(bellTx(h, int64(1000+i), "Notice", "id", fmt.Sprint(i+1), "to", alice, "from", "gno.land/r/acme/quests", "kind", "claim", "title", "hi", "link", ""), 1003)
	}
	e.HandleTx(bellTx("d1", 1004, "NoticeDismissed", "id", "2", "to", alice, "from", "gno.land/r/acme/quests"), 1004)
	if got := st.RecentOf(alice); len(got) != 2 || got[0].NoticeID != 3 || got[1].NoticeID != 1 {
		t.Fatalf("after dismiss = %+v", got)
	}
	e.HandleTx(bellTx("r1", 1005, "NoticeRead", "id", "1", "to", alice, "from", "gno.land/r/acme/quests"), 1005)
	e.HandleTx(bellTx("c1", 1006, "NoticesCleared", "to", alice, "count", "1"), 1006)
	if got := st.RecentOf(alice); len(got) != 1 || got[0].NoticeID != 3 {
		t.Fatalf("after clear = %+v", got)
	}
}

func TestFullInboxWarnsOncePerDay(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	e.HandleTx(bellTx("f1", 1000, "NoticeRefused", "to", alice, "from", "gno.land/r/acme/quests", "reason", "inbox_full"), 1000)
	e.HandleTx(bellTx("f2", 1001, "NoticeRefused", "to", alice, "from", "gno.land/r/acme/quests", "reason", "inbox_full"), 1001)
	e.HandleTx(bellTx("f3", 1002, "NoticeRefused", "to", alice, "from", "gno.land/r/acme/quests", "reason", "not_allowed"), 1002)
	if len(rec.msgs) != 1 || rec.msgs[0].msg.Title != "Your Bellcote inbox is full" {
		t.Fatalf("msgs = %+v", rec.msgs)
	}
}

func TestPaymentUsesTheTokensDecimals(t *testing.T) {
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	husd := "gno.land/r/g1rjw4nel8mu4x90nxe5prl78x04q64vs2ukfmmf/hearth/husd"
	asked := ""
	dec := func(id string) (int, bool) { asked = id; return 6, id == husd+".HUSD.0000000" }
	e := New(Config{BellPkg: bellPkg, GnowebURL: "https://onyx.testnets.gno.land", MaxAlertAge: 100, Decimals: dec}, st, rec)
	st.Link("tg:111", alice)
	grc20 := "gno.land/p/nt/grc20/v0"
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "6", "owner", alice, "pkg_path", grc20, "event_type", "Transfer", "attr_key", "to"), 1000)
	e.HandleTx(gnoTx("t1", 1000, grc20, "Transfer", "token", husd+".HUSD.0000000", "from", recipient, "to", alice, "value", "102500000"), 1000)
	if len(rec.msgs) != 1 {
		t.Fatalf("got %d messages", len(rec.msgs))
	}
	if v := rec.msgs[0].msg.Fields[0].Value; v != "102.5 HUSD" || asked != husd+".HUSD.0000000" {
		t.Errorf("amount = %q, asked %q", v, asked)
	}
}

func TestFakeWugnotIsToldApart(t *testing.T) {
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	grc20 := "gno.land/p/nt/grc20/v0"
	fake := "gno.land/r/g1rjw4nel8mu4x90nxe5prl78x04q64vs2ukfmmf/wugnot"
	e.HandleTx(bellTx("w1", 990, "WatchAdded", "id", "6", "owner", alice, "pkg_path", grc20, "event_type", "Transfer", "attr_key", "to"), 1000)
	e.HandleTx(gnoTx("t1", 1000, grc20, "Transfer", "token", fake+".wugnot.0000000", "from", recipient, "to", alice, "value", "1000"), 1000)
	if len(rec.msgs) != 1 {
		t.Fatalf("got %d messages", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if strings.Contains(m.Title, "Payment received") || !strings.Contains(m.Title, "g1rjw4n…kfmmf/wugnot") {
		t.Errorf("a look-alike must not read like the real thing: %q", m.Title)
	}
	if strings.Contains(m.Fields[0].Value, "GNOT") {
		t.Errorf("a look-alike must not be counted in GNOT: %q", m.Fields[0].Value)
	}
	var tok string
	for _, f := range m.Fields {
		if f.Name == "Token" {
			tok = f.Value
		}
	}
	if tok != "g1rjw4n…kfmmf/wugnot" {
		t.Errorf("token field = %q", tok)
	}
}

func TestMarkReadIsConfirmed(t *testing.T) {
	quests := "gno.land/r/acme/quests"
	e, st, rec := setup(t)
	st.Link("tg:111", alice)
	e.HandleTx(bellTx("n1", 1000, "Notice", "id", "2", "to", alice, "from", quests, "kind", "claim", "title", "Your quest #2 was claimed", "link", ""), 1000)
	rec.msgs = nil
	e.HandleTx(bellTx("a1", 1001, "NoticeRead", "id", "2", "to", alice, "from", quests), 1001)
	if len(rec.msgs) != 1 || rec.msgs[0].msg.Title != "Marked read" || !strings.Contains(rec.msgs[0].msg.Body, "Your quest #2 was claimed") {
		t.Fatalf("one read: %+v", rec.msgs)
	}
	rec.msgs = nil
	tx := bellTx("d1", 1002, "NoticeRead", "id", "3", "to", alice, "from", quests)
	tx.Response.Events = append(tx.Response.Events, bellTx("x", 1002, "NoticeDismissed", "id", "3", "to", alice).Response.Events...)
	e.HandleTx(tx, 1002)
	if len(rec.msgs) != 0 {
		t.Errorf("dismissing stays quiet: %+v", rec.msgs)
	}
	all := bellTx("aa", 1003, "NoticeRead", "id", "4", "to", alice, "from", quests)
	all.Response.Events = append(all.Response.Events, bellTx("y", 1003, "NoticeRead", "id", "5", "to", alice, "from", quests).Response.Events...)
	e.HandleTx(all, 1003)
	if len(rec.msgs) != 1 || rec.msgs[0].msg.Title != "2 notices marked read" {
		t.Errorf("mark all read: %+v", rec.msgs)
	}
	rec.msgs = nil
	e.HandleTx(bellTx("old", 10, "NoticeRead", "id", "6", "to", alice, "from", quests), 5000)
	if len(rec.msgs) != 0 {
		t.Error("old receipts during catch-up stay quiet")
	}
}

// A watch can follow one thing rather than everything that names the
// watcher: "key:value" for a short value, "key:<first 32 hex of SHA-256>"
// for one a watch can't hold. Shapes are Day 100's Claim and Kini's
// FactChanged as they appear on mainnet.
func TestWatchMatchesAFixedValue(t *testing.T) {
	e, st, rec := setup(t)
	const day100 = "gno.land/r/nym-finney001/day100"
	const kini = "gno.land/r/nym-kiniapp001/kini/v0"
	const tavern = "gno.land/r/nym-finney001/tavern"
	const fact = "gno.land/r/nym-kiniapp001/pools/v0:gns-per-gnot"
	hash := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:16]) }
	st.Link("tg:1", alice)
	st.Link("tg:2", recipient)
	watch := func(id, owner, pkg, typ, attr string) {
		e.HandleTx(bellTx("w"+id, 90, "WatchAdded", "id", id, "owner", owner, "pkg_path", pkg, "event_type", typ, "attr_key", attr), 100)
	}
	watch("1", alice, day100, "Claim", "founding:true")
	watch("2", recipient, day100, "Claim", "favorite:"+hash(tavern))
	watch("3", alice, kini, "FactChanged", "fact:"+hash(fact))
	watch("4", recipient, day100, "Claim", "address") // the old meaning still holds

	claim := func(h, founding, favorite string) {
		e.HandleTx(gnoTx(h, 100, day100, "Claim", "serial", "7", "address", "g1z98djfjxyccp6hnlhehuprqq4xwtjkrlwqnkz0", "day", "95", "founding", founding, "favorite", favorite), 100)
	}
	claim("c1", "true", tavern)                     // both fixed watches ring
	claim("c2", "false", "gno.land/r/someone/else") // neither does
	e.HandleTx(gnoTx("k1", 100, kini, "FactChanged", "fact", fact, "value", "4.12", "note", ""), 100)
	e.HandleTx(gnoTx("k2", 100, kini, "FactChanged", "fact", "gno.land/r/nym-kiniapp001/pools/v0:router-fee-bps", "value", "15", "note", ""), 100)

	var got []string
	for _, m := range rec.msgs {
		got = append(got, m.chat+" "+m.msg.Title+" | "+m.msg.Context)
	}
	want := []string{
		"tg:1 Day100 · Claim | Founding: true",
		"tg:2 Day100 · Claim | Favorite: nym-finney001/tavern",
		"tg:1 Kini · gns-per-gnot is now 4.12 | A fact you follow on Kini changed.",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFixedValueKeepsKeysWithAColon(t *testing.T) {
	ev := indexer.Event{Attrs: []indexer.Attr{{Key: "a:b", Value: alice}}}
	if !watchMatches(ev, state.Watch{Owner: alice, AttrKey: "a:b"}) {
		t.Error("an attribute literally named a:b should still match the watcher's address")
	}
	if watchMatches(indexer.Event{Attrs: []indexer.Attr{{Key: "a", Value: "c"}}}, state.Watch{Owner: alice, AttrKey: "a:b"}) {
		t.Error("a:b must not match a=c")
	}
	if watchMatches(indexer.Event{Attrs: []indexer.Attr{{Key: "a", Value: "b"}}}, state.Watch{Owner: alice, AttrKey: "a:"}) {
		t.Error("an empty fixed value is not a filter")
	}
}

// Coo's Claimed, as the first outside user got it on mainnet (block
// 2,351,282): the alert should read like a person wrote it.
func TestCooClaimReadsPlainly(t *testing.T) {
	e, st, rec := setup(t)
	const coo = "gno.land/r/nym-coogift777/coo"
	st.Link("tg:1", alice)
	e.HandleTx(bellTx("w1", 90, "WatchAdded", "id", "1", "owner", alice, "pkg_path", coo, "event_type", "Claimed", "attr_key", "campaignId:4"), 100)
	e.HandleTx(gnoTx("c1", 100, coo, "Claimed", "campaignId", "4",
		"pubKey", "b6aa6d8e8f63ffce9d04421df18ec88167195a76ec3cd047962b90c99e5ba3c1", "asset", "ugnot",
		"recipient", recipient, "keeper", "g1w8xnyqqqqqqqqqqqqqqqqqqqqqqqqqqqqtce0n", "amount", "1000000",
		"claimed", "1", "maxClaims", "1", "shortfall", "0", "claimFee", "0", "card", ""), 100)
	if len(rec.msgs) != 1 {
		t.Fatalf("want one alert, got %d", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if m.Title != "Coo · Gift claimed" || m.Context != "Campaign #4" || m.Icon != "🎁" {
		t.Errorf("title/context = %q / %q", m.Title, m.Context)
	}
	for _, f := range m.Fields {
		if f.Name == "Pub key" || f.Name == "Asset" || f.Name == "Campaign" || f.Name == "More" {
			t.Errorf("%s should not be shown: %+v", f.Name, m.Fields)
		}
		if f.Name == "Amount" && f.Value != "1 GNOT" {
			t.Errorf("amount = %q, want 1 GNOT", f.Value)
		}
	}
	if m.Buttons[0].Label != "Open Coo" || m.MuteName != "Coo" {
		t.Errorf("button %q, mute %q", m.Buttons[0].Label, m.MuteName)
	}
	// The watcher's own address reads "You".
	e.HandleTx(gnoTx("c2", 100, coo, "Claimed", "campaignId", "4", "asset", "ugnot", "recipient", alice, "amount", "2500000"), 100)
	last := rec.msgs[len(rec.msgs)-1].msg
	if last.Fields[0].Name != "Recipient" || last.Fields[0].Value != "You" || last.Fields[1].Value != "2.5 GNOT" {
		t.Errorf("fields = %+v", last.Fields)
	}
}

// Kini's FactChanged as the Kini builder sent it on mainnet (block 2353256).
func TestKiniFactReadsPlainly(t *testing.T) {
	e, st, rec := setup(t)
	const kini = "gno.land/r/nym-kiniapp001/kini/v0"
	st.Link("tg:1", alice)
	e.HandleTx(bellTx("w1", 90, "WatchAdded", "id", "6", "owner", alice, "pkg_path", kini, "event_type", "FactChanged", "attr_key", "fact:6322988b9ea3f26905d15945737c8fb4"), 100)
	e.HandleTx(gnoTx("k1", 100, kini, "FactChanged", "fact", "gno.land/r/nym-kiniapp001/sandbox/v0:number", "value", "7", "note", ""), 100)
	e.HandleTx(gnoTx("k2", 100, kini, "FactChanged", "fact", "gno.land/r/nym-kiniapp001/sandbox/v0:uses", "value", "7", "note", ""), 100)
	e.HandleTx(gnoTx("k3", 101, kini, "FactChanged", "fact", "gno.land/r/nym-kiniapp001/sandbox/v0:number", "value", "11", "note", "set from the sandbox"), 101)
	if len(rec.msgs) != 2 {
		t.Fatalf("want 2 alerts (number only), got %d", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if m.Title != "Kini · number is now 7" || m.Context != "A fact you follow on Kini changed." || m.Icon != "📰" {
		t.Errorf("title/context/icon = %q / %q / %q", m.Title, m.Context, m.Icon)
	}
	for _, f := range m.Fields {
		if f.Name == "Note" || f.Name == "Fact" || f.Name == "Value" {
			t.Errorf("%s should not be a field: %+v", f.Name, m.Fields)
		}
	}
	if m.Fields[0].Name != "Source" || m.Fields[0].Value != "nym-kiniapp001/sandbox/v0" {
		t.Errorf("fields = %+v", m.Fields)
	}
	if c := rec.msgs[1].msg.Context; c != "Set from the sandbox." {
		t.Errorf("a note should become the context line, got %q", c)
	}
}

func TestPokeReadsPlainly(t *testing.T) {
	e, st, rec := setup(t)
	const pk = "gno.land/r/g1vnnne2qlv0uxesvga7tqse7dhen4jt0sra2cp5/poke/v1"
	st.Link("tg:1", alice)
	e.HandleTx(bellTx("w1", 90, "WatchAdded", "id", "1", "owner", alice, "pkg_path", pk, "event_type", "Poked", "attr_key", "to"), 100)
	e.HandleTx(gnoTx("p1", 100, pk, "Poked", "to", alice, "from", recipient, "message", "gm, your turn", "count", "3"), 100)
	if len(rec.msgs) != 1 {
		t.Fatalf("want 1 alert, got %d", len(rec.msgs))
	}
	m := rec.msgs[0].msg
	if m.Title != "Poke · You got poked" || m.Icon != "👉" || !strings.HasSuffix(m.Context, "poked you. \"gm, your turn\"") {
		t.Errorf("title %q, icon %q, context %q", m.Title, m.Icon, m.Context)
	}
	if len(m.Fields) != 1 || m.Fields[0].Name != "Block" {
		t.Errorf("only the block should be left: %+v", m.Fields)
	}
}
