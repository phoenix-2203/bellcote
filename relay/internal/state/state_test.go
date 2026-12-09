package state

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Advance(42)
	s.PutWatch(Watch{ID: 7, Owner: "g1a", PkgPath: "gno.land/r/x", EventType: "E"})
	s.Link("tg:1001", "g1a")
	s.Link("dc:555", "g1a")
	s.MarkSent("k1")
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if r.Cursor() != 42 {
		t.Errorf("cursor = %d", r.Cursor())
	}
	if len(r.WatchesFor("gno.land/r/x", "E")) != 1 {
		t.Error("watch lost on reload")
	}
	if a, _ := r.AddressOf("tg:1001"); a != "g1a" {
		t.Error("telegram link lost on reload")
	}
	if a, _ := r.AddressOf("dc:555"); a != "g1a" {
		t.Error("discord link lost on reload")
	}
	if r.MarkSent("k1") {
		t.Error("dedupe key lost on reload")
	}
}

// TestMigratesTelegramOnlyState loads a state file in the format the first
// relay version wrote (the one running on the VPS), and checks that links,
// open codes and dedupe keys all carry over.
func TestMigratesTelegramOnlyState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	legacy := `{
 "cursor": 1699331,
 "watches": {"1": {"id":1,"owner":"g1vnn","pkg_path":"gno.land/r/x/tengen/v3","event_type":"ChallengeCreated","attr_key":"opponent"}},
 "pending": {"abc": {"chat_id": 777, "expires": "2999-01-01T00:00:00Z"}},
 "chats": {"g1vnn": [1234567890, -1001234]},
 "chat_user": {"1234567890": "g1vnn", "-1001234": "g1vnn"},
 "sent": ["zUq4020Kzt2ZmicL5y/aSfOXZ=/0/1234567890", "N9tN/0/-1001234"]
}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := s.TargetsOf("g1vnn")
	if len(got) != 2 || got[0] != "tg:-1001234" && got[1] != "tg:-1001234" {
		t.Errorf("targets = %v", got)
	}
	if a, ok := s.AddressOf("tg:1234567890"); !ok || a != "g1vnn" {
		t.Error("telegram chat link not migrated")
	}
	if tgt, ok := s.TakePending("abc", time.Now()); !ok || tgt != "tg:777" {
		t.Errorf("pending code not migrated: %q %v", tgt, ok)
	}
	if s.MarkSent("zUq4020Kzt2ZmicL5y/aSfOXZ=/0/tg:1234567890") {
		t.Error("dedupe key not migrated (hash contains a slash)")
	}
	if s.MarkSent("N9tN/0/tg:-1001234") {
		t.Error("dedupe key for a group chat not migrated")
	}
	if s.Cursor() != 1699331 || len(s.WatchesOf("g1vnn")) != 1 {
		t.Error("cursor or watches lost in migration")
	}

	// Saving drops the legacy fields; reloading is stable.
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if string(b) == "" || containsAny(string(b), `"chats"`, `"chat_user"`, `"chat_id"`) {
		t.Errorf("legacy fields still written:\n%s", b)
	}
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.TargetsOf("g1vnn")) != 2 {
		t.Error("targets changed after a second load")
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
	}
	return false
}

func TestTargets(t *testing.T) {
	if MakeTarget(Discord, "42") != "dc:42" {
		t.Fatal("MakeTarget")
	}
	p, id := SplitTarget("tg:-100123")
	if p != Telegram || id != "-100123" {
		t.Fatalf("SplitTarget = %q %q", p, id)
	}
}

func TestCursorNeverMovesBack(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "s.json"))
	s.Advance(10)
	s.Advance(5)
	if s.Cursor() != 10 {
		t.Fatalf("cursor = %d", s.Cursor())
	}
}

func TestPendingCodes(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "s.json"))
	now := time.Now()
	s.AddPending("h1", "tg:5", now.Add(time.Minute))
	s.AddPending("h2", "tg:5", now.Add(time.Minute)) // replaces h1 for this chat
	if _, ok := s.TakePending("h1", now); ok {
		t.Error("old code should be replaced")
	}
	if tgt, ok := s.TakePending("h2", now); !ok || tgt != "tg:5" {
		t.Error("code should match chat 5")
	}
	if _, ok := s.TakePending("h2", now); ok {
		t.Error("a code can only be used once")
	}
	s.AddPending("h3", "dc:6", now.Add(-time.Second))
	if _, ok := s.TakePending("h3", now); ok {
		t.Error("expired code must not link")
	}
}

func TestLinkMovesTargetBetweenAddresses(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "s.json"))
	s.Link("tg:1", "g1a")
	s.Link("dc:2", "g1a")
	s.Link("tg:1", "g1b")
	if got := s.TargetsOf("g1a"); len(got) != 1 || got[0] != "dc:2" {
		t.Errorf("g1a targets = %v", got)
	}
	if got := s.TargetsOf("g1b"); len(got) != 1 || got[0] != "tg:1" {
		t.Errorf("g1b targets = %v", got)
	}
	if got := s.UnlinkAddress("g1a"); len(got) != 1 {
		t.Errorf("unlinked = %v", got)
	}
	if _, ok := s.AddressOf("dc:2"); ok {
		t.Error("dc:2 should be unlinked")
	}
	if s.Unlink("tg:1") != "g1b" {
		t.Error("Unlink should return the old address")
	}
}

func TestSentIsBounded(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "s.json"))
	for i := 0; i < MaxSent+10; i++ {
		s.MarkSent(fmt.Sprint(i))
	}
	if !s.MarkSent("0") {
		t.Error("oldest key should have been forgotten")
	}
	if s.MarkSent(fmt.Sprint(MaxSent + 9)) {
		t.Error("newest key must still be remembered")
	}
}

func TestMutes(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_000_000, 0)
	st.RememberSource("abc", "gno.land/r/x/tengen/v3")
	st.MuteSource("tg:1", "abc", now.Add(8*time.Hour))

	if !st.IsMuted("tg:1", "abc", now) || st.IsMuted("tg:2", "abc", now) {
		t.Fatal("mute should apply to its chat only")
	}
	if ms := st.MutesOf("tg:1", now); len(ms) != 1 || ms[0].Source != "gno.land/r/x/tengen/v3" {
		t.Fatalf("MutesOf = %+v", ms)
	}
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	re, err := Open(st.path)
	if err != nil {
		t.Fatal(err)
	}
	if !re.IsMuted("tg:1", "abc", now) {
		t.Fatal("mute should survive a restart")
	}
	if re.IsMuted("tg:1", "abc", now.Add(8*time.Hour)) {
		t.Fatal("mute should expire")
	}
	re.MuteSource("tg:1", "abc", now.Add(time.Hour))
	re.Link("tg:1", "g1a")
	re.Unlink("tg:1")
	if re.IsMuted("tg:1", "abc", now) {
		t.Fatal("unlinking a chat should clear its mutes")
	}
	re.MuteSource("tg:1", "abc", now.Add(time.Hour))
	if n := re.UnmuteAll("tg:1"); n != 1 || re.IsMuted("tg:1", "abc", now) {
		t.Fatalf("UnmuteAll = %d", n)
	}
}

func TestRecentInbox(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < MaxRecent+3; i++ {
		st.AddRecent("g1a", Recent{Key: fmt.Sprint("k", i), Kind: "notice", NoticeID: uint64(i), Title: fmt.Sprint("n", i)})
	}
	st.AddRecent("g1a", Recent{Key: "k12", Title: "duplicate"})
	got := st.RecentOf("g1a")
	if len(got) != MaxRecent || got[0].Title != "n12" || got[MaxRecent-1].Title != "n3" {
		t.Fatalf("inbox = %d items, first %q, last %q", len(got), got[0].Title, got[len(got)-1].Title)
	}
	st.MarkNoticeRead("g1a", 11)
	if err := st.Save(); err != nil {
		t.Fatal(err)
	}
	re, _ := Open(st.path)
	for _, r := range re.RecentOf("g1a") {
		if r.NoticeID == 11 && !r.Read {
			t.Fatal("read flag should persist")
		}
		if r.NoticeID == 12 && r.Read {
			t.Fatal("only notice 11 was read")
		}
	}
	if len(re.RecentOf("g1b")) != 0 {
		t.Fatal("inboxes are per address")
	}
}

func TestClaimPendingIsBoundToTheSigner(t *testing.T) {
	st, _ := Open(filepath.Join(t.TempDir(), "s.json"))
	now := time.Now()
	st.AddPending("secret1", "tg:1", now.Add(time.Minute))
	st.AddPending("secret2", "dc:2", now.Add(time.Minute))
	if LinkHash("secret1", "g1a") == LinkHash("secret1", "g1b") {
		t.Fatal("the hash must depend on the address")
	}
	if _, ok := st.ClaimPending("g1b", LinkHash("secret1", "g1a"), now); ok {
		t.Fatal("another address must not claim the code")
	}
	if tgt, ok := st.ClaimPending("g1a", LinkHash("secret1", "g1a"), now); !ok || tgt != "tg:1" {
		t.Fatalf("claim = %q %v", tgt, ok)
	}
	if _, ok := st.ClaimPending("g1a", LinkHash("secret1", "g1a"), now); ok {
		t.Fatal("a code works once")
	}
	if _, ok := st.ClaimPending("g1c", LinkHash("secret2", "g1c"), now.Add(2*time.Minute)); ok {
		t.Fatal("an expired code must not link")
	}
	// Same answer as the signing page and `printf '%s' 'abc:g1xyz' | shasum -a 256`.
	if got := LinkHash("abc", "g1xyz"); got != "08a6206124ca7d72c76d7d6153c5800e3a1d2951237e03551a46fc63948f80a7" {
		t.Fatalf("LinkHash = %s", got)
	}
}
