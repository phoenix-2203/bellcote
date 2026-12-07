// Package state holds what the relay must remember between restarts: where
// it is in the chain, the watches it rebuilt from Bellcote's events, which
// chats belong to which addresses, open link codes, and recent deliveries.
package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Watch mirrors a watch registered on chain with AddWatch.
type Watch struct {
	ID        uint64 `json:"id"`
	Owner     string `json:"owner"`
	PkgPath   string `json:"pkg_path"`
	EventType string `json:"event_type"`
	AttrKey   string `json:"attr_key"`
}

// Pending is a link code the bot handed to a chat, waiting for the matching
// LinkChannel call on chain.
type Pending struct {
	ChatID  int64     `json:"chat_id"`
	Expires time.Time `json:"expires"`
}

// MaxSent bounds the dedupe list.
const MaxSent = 5000

type data struct {
	Cursor   int64              `json:"cursor"`
	Watches  map[uint64]Watch   `json:"watches"`
	Pending  map[string]Pending `json:"pending"`   // code hash -> chat
	Chats    map[string][]int64 `json:"chats"`     // address -> chat IDs
	ChatUser map[int64]string   `json:"chat_user"` // chat ID -> address
	Sent     []string           `json:"sent"`      // FIFO of delivery keys
}

// Store is the relay's state. All methods are safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	path    string
	d       data
	sentSet map[string]struct{}
}

// Open loads state from path, or starts empty if the file does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	s.d = data{
		Watches:  map[uint64]Watch{},
		Pending:  map[string]Pending{},
		Chats:    map[string][]int64{},
		ChatUser: map[int64]string{},
	}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &s.d); err != nil {
			return nil, err
		}
	}
	if s.d.Watches == nil {
		s.d.Watches = map[uint64]Watch{}
	}
	if s.d.Pending == nil {
		s.d.Pending = map[string]Pending{}
	}
	if s.d.Chats == nil {
		s.d.Chats = map[string][]int64{}
	}
	if s.d.ChatUser == nil {
		s.d.ChatUser = map[int64]string{}
	}
	s.sentSet = make(map[string]struct{}, len(s.d.Sent))
	for _, k := range s.d.Sent {
		s.sentSet[k] = struct{}{}
	}
	return s, nil
}

// Save writes state atomically: a temp file, then a rename.
func (s *Store) Save() error {
	s.mu.Lock()
	b, err := json.MarshalIndent(s.d, "", " ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".state-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}

// Cursor is the highest block height fully handled.
func (s *Store) Cursor() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Cursor
}

// Advance moves the cursor forward; it never moves back.
func (s *Store) Advance(height int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if height > s.d.Cursor {
		s.d.Cursor = height
	}
}

// PutWatch records a watch. RemoveWatch deletes it. Both are idempotent, so
// replaying the same block twice is harmless.
func (s *Store) PutWatch(w Watch) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Watches[w.ID] = w
}

func (s *Store) RemoveWatch(id uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.d.Watches, id)
}

// WatchesFor returns watches on pkgPath for eventType.
func (s *Store) WatchesFor(pkgPath, eventType string) []Watch {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Watch
	for _, w := range s.d.Watches {
		if w.PkgPath == pkgPath && w.EventType == eventType {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// WatchesOf returns an owner's watches, oldest first.
func (s *Store) WatchesOf(owner string) []Watch {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Watch
	for _, w := range s.d.Watches {
		if w.Owner == owner {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AddPending opens a link code for a chat. A chat has at most one open code.
func (s *Store) AddPending(hash string, chatID int64, expires time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, p := range s.d.Pending {
		if p.ChatID == chatID {
			delete(s.d.Pending, h)
		}
	}
	s.d.Pending[hash] = Pending{ChatID: chatID, Expires: expires}
}

// TakePending returns and removes the open code for hash, if it has not expired.
func (s *Store) TakePending(hash string, now time.Time) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.d.Pending[hash]
	if !ok {
		return 0, false
	}
	delete(s.d.Pending, hash)
	if now.After(p.Expires) {
		return 0, false
	}
	return p.ChatID, true
}

// PruneExpired drops expired link codes.
func (s *Store) PruneExpired(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, p := range s.d.Pending {
		if now.After(p.Expires) {
			delete(s.d.Pending, h)
		}
	}
}

// Link binds a chat to an address. A chat follows one address; linking it to
// a new address moves it.
func (s *Store) Link(chatID int64, addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unlinkChatLocked(chatID)
	s.d.ChatUser[chatID] = addr
	s.d.Chats[addr] = append(s.d.Chats[addr], chatID)
}

// UnlinkChat removes one chat's binding and returns the address it had.
func (s *Store) UnlinkChat(chatID int64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unlinkChatLocked(chatID)
}

func (s *Store) unlinkChatLocked(chatID int64) string {
	addr, ok := s.d.ChatUser[chatID]
	if !ok {
		return ""
	}
	delete(s.d.ChatUser, chatID)
	chats := s.d.Chats[addr]
	for i, c := range chats {
		if c == chatID {
			chats = append(chats[:i], chats[i+1:]...)
			break
		}
	}
	if len(chats) == 0 {
		delete(s.d.Chats, addr)
	} else {
		s.d.Chats[addr] = chats
	}
	return addr
}

// UnlinkAddress removes every chat bound to addr and returns them.
func (s *Store) UnlinkAddress(addr string) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	chats := append([]int64(nil), s.d.Chats[addr]...)
	for _, c := range chats {
		delete(s.d.ChatUser, c)
	}
	delete(s.d.Chats, addr)
	return chats
}

// ChatsOf returns the chats bound to addr.
func (s *Store) ChatsOf(addr string) []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int64(nil), s.d.Chats[addr]...)
}

// AddressOf returns the address a chat is bound to.
func (s *Store) AddressOf(chatID int64) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.d.ChatUser[chatID]
	return a, ok
}

// MarkSent records a delivery key and reports whether it was new. Keys beyond
// MaxSent are forgotten oldest first.
func (s *Store) MarkSent(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, dup := s.sentSet[key]; dup {
		return false
	}
	s.sentSet[key] = struct{}{}
	s.d.Sent = append(s.d.Sent, key)
	if over := len(s.d.Sent) - MaxSent; over > 0 {
		for _, k := range s.d.Sent[:over] {
			delete(s.sentSet, k)
		}
		s.d.Sent = append([]string(nil), s.d.Sent[over:]...)
	}
	return true
}
