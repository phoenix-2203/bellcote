// Package relay follows the chain: it catches up from the saved height,
// then streams live transactions, filling any gap before handling each one.
package relay

import (
	"context"
	"log"
	"time"

	"bellcote/relay/internal/engine"
	"bellcote/relay/internal/indexer"
	"bellcote/relay/internal/state"
)

// Source is what the relay needs from an indexer.
type Source interface {
	Head(ctx context.Context) (int64, error)
	Range(ctx context.Context, from, to int64) ([]indexer.Tx, error)
	Subscribe(ctx context.Context, fn func(indexer.Tx) error) error
}

// Follower drives the engine from a Source.
type Follower struct {
	Src         Source
	Engine      *engine.Engine
	Store       *state.Store
	Window      int64 // blocks per catch-up query
	StartHeight int64 // used only when the store has no cursor yet
	Backoff     time.Duration
	MaxBackoff  time.Duration

	head int64
}

// Run follows the chain until ctx ends.
func (f *Follower) Run(ctx context.Context) error {
	if f.Window <= 0 {
		f.Window = 500
	}
	if f.Backoff <= 0 {
		f.Backoff = 2 * time.Second
	}
	if f.MaxBackoff <= 0 {
		f.MaxBackoff = time.Minute
	}
	wait := f.Backoff
	for ctx.Err() == nil {
		err := f.session(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log.Printf("relay: %v; reconnecting in %s", err, wait)
		sleep(ctx, wait)
		if wait *= 2; wait > f.MaxBackoff {
			wait = f.MaxBackoff
		}
		if err == nil {
			wait = f.Backoff
		}
	}
	return ctx.Err()
}

// session catches up, then streams until the stream fails.
func (f *Follower) session(ctx context.Context) error {
	head, err := f.Src.Head(ctx)
	if err != nil {
		return err
	}
	f.head = head
	if f.Store.Cursor() == 0 {
		start := f.StartHeight
		if start <= 0 {
			start = head
		}
		f.Store.Advance(start - 1)
		log.Printf("relay: first run, starting at block %d", start)
	}
	if err := f.catchUp(ctx, f.Store.Cursor(), head); err != nil {
		return err
	}
	log.Printf("relay: caught up to block %d, streaming", head)
	return f.Src.Subscribe(ctx, func(tx indexer.Tx) error {
		if tx.Height > f.head {
			f.head = tx.Height
		}
		// Fill anything missed between catch-up and the stream, or after a
		// quiet period. Replays are safe: state changes are idempotent and
		// deliveries are deduplicated.
		if gapFrom := f.Store.Cursor() + 1; tx.Height > gapFrom {
			if err := f.catchUp(ctx, gapFrom, tx.Height-1); err != nil {
				return err
			}
		}
		f.Engine.HandleTx(tx, f.head)
		return nil
	})
}

// catchUp handles every transaction in [from, to], window by window.
func (f *Follower) catchUp(ctx context.Context, from, to int64) error {
	for lo := from; lo <= to; lo += f.Window {
		hi := lo + f.Window - 1
		if hi > to {
			hi = to
		}
		txs, err := f.Src.Range(ctx, lo, hi)
		if err != nil {
			return err
		}
		for _, tx := range txs {
			f.Engine.HandleTx(tx, f.head)
		}
		f.Store.Advance(hi)
	}
	return nil
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
