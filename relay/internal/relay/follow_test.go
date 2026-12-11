package relay

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/engine"
	"bellcote/relay/internal/indexer"
	"bellcote/relay/internal/state"
)

const (
	bellPkg = "gno.land/r/g1demo/bell/v0"
	tengen  = "gno.land/r/g16v9vvxxrazds3h2sv54j4fpc6z5jjxzvd8ysdl/tengen/v3"
	alice   = "g1v9kxjcm9ta047h6lta047h6lta047h6l43dz7h"
	bob     = "g1trngzkusd962v9feuq83axgd09n48g0kvu0z5y"
)

func event(hash string, height int64, pkg, typ string, kv ...string) indexer.Tx {
	ev := indexer.Event{Typename: "GnoEvent", Type: typ, PkgPath: pkg}
	for i := 0; i+1 < len(kv); i += 2 {
		ev.Attrs = append(ev.Attrs, indexer.Attr{Key: kv[i], Value: kv[i+1]})
	}
	tx := indexer.Tx{Hash: hash, Height: height}
	tx.Response.Events = []indexer.Event{ev}
	return tx
}

func challenge(height int64) indexer.Tx {
	return event(fmt.Sprintf("c%d", height), height, tengen, "ChallengeCreated", "gameID", fmt.Sprint(height), "creator", bob, "opponent", alice)
}

// fakeSource is an indexer whose chain is a fixed list of transactions.
// Each session streams its own list, then either fails or waits.
type fakeSource struct {
	mu       sync.Mutex
	chain    []indexer.Tx
	heads    []int64        // Head answer for each session
	streams  [][]indexer.Tx // what each session's stream delivers
	fail     []bool         // whether each session's stream then drops
	ranges   [][2]int64     // every Range call
	sessions int
	streamed chan int // gets the session number once its stream is idle
}

func (s *fakeSource) Head(ctx context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.heads[s.sessions], nil
}

func (s *fakeSource) Range(ctx context.Context, from, to int64) ([]indexer.Tx, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ranges = append(s.ranges, [2]int64{from, to})
	var out []indexer.Tx
	for _, tx := range s.chain {
		if tx.Height >= from && tx.Height <= to {
			out = append(out, tx)
		}
	}
	return out, nil
}

func (s *fakeSource) Subscribe(ctx context.Context, fn func(indexer.Tx) error) error {
	s.mu.Lock()
	n := s.sessions
	s.sessions++
	stream, fail := s.streams[n], s.fail[n]
	s.mu.Unlock()
	for _, tx := range stream {
		if err := fn(tx); err != nil {
			return err
		}
	}
	if fail {
		return errors.New("stream dropped")
	}
	s.streamed <- n
	<-ctx.Done()
	return ctx.Err()
}

type recorder struct {
	mu   sync.Mutex
	msgs []string
}

func (r *recorder) Send(target string, m alert.Message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, m.Title)
}

func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.msgs)
}

// TestCatchUpGapFillAndReconnect follows a chain through a first run, a gap
// in the stream, a dropped stream and a reconnect. Every alert arrives once,
// and an event older than MaxAlertAge updates state without ringing.
func TestCatchUpGapFillAndReconnect(t *testing.T) {
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	st.Link("tg:1", alice)
	rec := &recorder{}
	eng := engine.New(engine.Config{BellPkg: bellPkg, GnowebURL: "https://onyx.testnets.gno.land", MaxAlertAge: 100}, st, rec)

	src := &fakeSource{
		chain: []indexer.Tx{
			event("w", 100, bellPkg, "WatchAdded", "id", "1", "owner", alice, "pkg_path", tengen, "event_type", "ChallengeCreated", "attr_key", "opponent"),
			challenge(150),  // during catch-up, too old to ring
			challenge(1203), // only reachable by filling the gap
			challenge(1205), // streamed, then replayed after the reconnect
		},
		heads:    []int64{1200, 1210},
		streams:  [][]indexer.Tx{{challenge(1205)}, nil},
		fail:     []bool{true, false},
		streamed: make(chan int, 2),
	}
	f := &Follower{Src: src, Engine: eng, Store: st, Window: 500, StartHeight: 100, Backoff: time.Millisecond}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- f.Run(ctx) }()
	select {
	case n := <-src.streamed:
		if n != 1 {
			t.Fatalf("expected the second session to be streaming, got session %d", n)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the follower never reconnected")
	}
	cancel()
	<-done

	if n := len(st.WatchesOf(alice)); n != 1 {
		t.Errorf("the watch from block 100 should be in state, got %d", n)
	}
	if got := rec.count(); got != 2 {
		t.Fatalf("want 2 alerts (blocks 1203 and 1205, once each), got %d: %v", got, rec.msgs)
	}
	if c := st.Cursor(); c != 1210 {
		t.Errorf("cursor = %d, want 1210", c)
	}

	want := [][2]int64{
		{99, 598}, {599, 1098}, {1099, 1200}, // first run, in windows
		{1201, 1204}, // the gap before the streamed block
		{1205, 1210}, // the reconnect catches up from the saved cursor
	}
	if fmt.Sprint(src.ranges) != fmt.Sprint(want) {
		t.Errorf("range calls = %v, want %v", src.ranges, want)
	}
}
