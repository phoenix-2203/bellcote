package state

import (
	"fmt"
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
	s.Link(1001, "g1a")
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
	if a, _ := r.AddressOf(1001); a != "g1a" {
		t.Error("link lost on reload")
	}
	if r.MarkSent("k1") {
		t.Error("dedupe key lost on reload")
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
	s.AddPending("h1", 5, now.Add(time.Minute))
	s.AddPending("h2", 5, now.Add(time.Minute)) // replaces h1 for chat 5
	if _, ok := s.TakePending("h1", now); ok {
		t.Error("old code should be replaced")
	}
	if c, ok := s.TakePending("h2", now); !ok || c != 5 {
		t.Error("code should match chat 5")
	}
	if _, ok := s.TakePending("h2", now); ok {
		t.Error("a code can only be used once")
	}
	s.AddPending("h3", 6, now.Add(-time.Second))
	if _, ok := s.TakePending("h3", now); ok {
		t.Error("expired code must not link")
	}
}

func TestLinkMovesChatBetweenAddresses(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "s.json"))
	s.Link(1, "g1a")
	s.Link(2, "g1a")
	s.Link(1, "g1b")
	if got := s.ChatsOf("g1a"); len(got) != 1 || got[0] != 2 {
		t.Errorf("g1a chats = %v", got)
	}
	if got := s.ChatsOf("g1b"); len(got) != 1 || got[0] != 1 {
		t.Errorf("g1b chats = %v", got)
	}
	if got := s.UnlinkAddress("g1a"); len(got) != 1 {
		t.Errorf("unlinked = %v", got)
	}
	if _, ok := s.AddressOf(2); ok {
		t.Error("chat 2 should be unlinked")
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
