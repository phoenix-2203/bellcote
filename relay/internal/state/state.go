// Package state holds what the relay must remember between restarts: where
// it is in the chain, the watches it rebuilt from Bellcote's events, which
// chats belong to which addresses, open link codes, and recent deliveries.
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
// LinkChannel call on chain. Target is where alerts will go, for example
// "tg:123456" for a Telegram chat or "dc:987654" for a Discord channel.
type Pending struct {
	Target  string    `json:"target"`
	Expires time.Time `json:"expires"`

	// LegacyChatID is the Telegram chat ID from state files written before
	// targets were platform-neutral. It is migrated on load.
	LegacyChatID int64 `json:"chat_id,omitempty"`
}

// Mute silences one source in one chat until a time.
type Mute struct {
	Source string    `json:"source"` // package path
	Until  time.Time `json:"until"`
}

// Recent is one alert kept for a user's in-chat inbox.
type Recent struct {
	Key      string    `json:"key"`  // the event it came from, for dedupe
	Kind     string    `json:"kind"` // "notice" or "watch"
	Title    string    `json:"title"`
	Context  string    `json:"context"`
	Source   string    `json:"source"`    // package path of the realm
	NoticeID uint64    `json:"notice_id"` // notices only
	Height   int64     `json:"height"`
	Time     time.Time `json:"time"`
	Read     bool      `json:"read"` // notices: acknowledged on chain
}

// MaxRecent is how many alerts the in-chat inbox keeps per address.
const MaxRecent = 10

// MaxSent bounds the dedupe list.
const MaxSent = 5000

// Target prefixes, one per delivery platform.
const (
	Telegram = "tg"
	Discord  = "dc"
)

// MakeTarget joins a platform prefix and a platform-specific ID.
func MakeTarget(platform, id string) string { return platform + ":" + id }

// SplitTarget returns a target's platform prefix and ID.
func SplitTarget(target string) (platform, id string) {
	platform, id, _ = strings.Cut(target, ":")
	return platform, id
}

type data struct {
	Cursor     int64               `json:"cursor"`
	Watches    map[uint64]Watch    `json:"watches"`
	Pending    map[string]Pending  `json:"pending"`     // code hash -> target
	Targets    map[string][]string `json:"targets"`     // address -> targets
	TargetUser map[string]string   `json:"target_user"` // target -> address
	Sent       []string            `json:"sent"`        // FIFO of delivery keys
	Mutes      map[string]Mute     `json:"mutes"`       // target + "|" + source key
	Sources    map[string]string   `json:"sources"`     // source key -> package path
	Recent     map[string][]Recent `json:"recent"`      // address -> newest first
	Reminded   map[string]int64    `json:"reminded"`    // address + "|" + topic -> unix time
	Webhooks   map[string]string   `json:"webhooks"`    // target -> URL that also gets its alerts

	// Telegram-only fields from earlier versions, migrated on load.
	LegacyChats    map[string][]int64 `json:"chats,omitempty"`
	LegacyChatUser map[int64]string   `json:"chat_user,omitempty"`
}

// Store is the relay's state. All methods are safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	path    string
	d       data
	sentSet map[string]struct{}
}

// Open loads state from path, or starts empty if the file does not exist.
// State written by earlier, Telegram-only versions is migrated.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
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
	if s.d.Targets == nil {
		s.d.Targets = map[string][]string{}
	}
	if s.d.TargetUser == nil {
		s.d.TargetUser = map[string]string{}
	}
	if s.d.Mutes == nil {
		s.d.Mutes = map[string]Mute{}
	}
	if s.d.Sources == nil {
		s.d.Sources = map[string]string{}
	}
	if s.d.Recent == nil {
		s.d.Recent = map[string][]Recent{}
	}
	s.migrate()
	if s.d.Webhooks == nil {
		s.d.Webhooks = map[string]string{}
	}
	s.sentSet = make(map[string]struct{}, len(s.d.Sent))
	for _, k := range s.d.Sent {
		s.sentSet[k] = struct{}{}
	}
	return s, nil
}

// migrate converts Telegram chat IDs from older state files into targets.
func (s *Store) migrate() {
	tg := func(id int64) string { return MakeTarget(Telegram, strconv.FormatInt(id, 10)) }
	for addr, chats := range s.d.LegacyChats {
		for _, c := range chats {
			t := tg(c)
			if _, done := s.d.TargetUser[t]; !done {
				s.d.Targets[addr] = append(s.d.Targets[addr], t)
				s.d.TargetUser[t] = addr
			}
		}
	}
	s.d.LegacyChats, s.d.LegacyChatUser = nil, nil

	for h, p := range s.d.Pending {
		if p.Target == "" && p.LegacyChatID != 0 {
			p.Target, p.LegacyChatID = tg(p.LegacyChatID), 0
			s.d.Pending[h] = p
		}
	}

	// Delivery keys end with the destination: "hash/event/chat" became
	// "hash/event/tg:chat". Tx hashes are base64 and may contain "/", so
	// only the last segment is examined.
	for i, k := range s.d.Sent {
		j := strings.LastIndex(k, "/")
		if j < 0 {
			continue
		}
		if id, err := strconv.ParseInt(k[j+1:], 10, 64); err == nil {
			s.d.Sent[i] = k[:j+1] + tg(id)
		}
	}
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

// AddPending opens a link code for a target. A target has at most one open code.
func (s *Store) AddPending(code, target string, expires time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, p := range s.d.Pending {
		if p.Target == target {
			delete(s.d.Pending, h)
		}
	}
	s.d.Pending[code] = Pending{Target: target, Expires: expires}
}

// LinkHash is what a user puts on chain to link a chat: the hex sha256 of
// the bot's secret code joined to their own address. Binding the address
// in means a hash copied from someone else's transaction is useless: it
// only matches the address that was meant to sign it.
func LinkHash(code, addr string) string {
	sum := sha256.Sum256([]byte(code + ":" + addr))
	return hex.EncodeToString(sum[:])
}

// ClaimPending finds the open code whose LinkHash for user equals
// codeHash, removes it and returns its target. A transaction from any other
// address, even with the same hash, matches nothing.
func (s *Store) ClaimPending(user, codeHash string, now time.Time) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for code, p := range s.d.Pending {
		if LinkHash(code, user) != codeHash {
			continue
		}
		delete(s.d.Pending, code)
		if now.After(p.Expires) || p.Target == "" {
			return "", false
		}
		return p.Target, true
	}
	return "", false
}

// TakePending returns and removes the open code, if it has not expired.
func (s *Store) TakePending(hash string, now time.Time) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.d.Pending[hash]
	if !ok {
		return "", false
	}
	delete(s.d.Pending, hash)
	if now.After(p.Expires) || p.Target == "" {
		return "", false
	}
	return p.Target, true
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

// Link binds a target to an address. A target follows one address; linking
// it to a new address moves it.
func (s *Store) Link(target, addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unlinkLocked(target)
	s.d.TargetUser[target] = addr
	s.d.Targets[addr] = append(s.d.Targets[addr], target)
}

// Unlink removes one target's binding and returns the address it had.
func (s *Store) Unlink(target string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unlinkLocked(target)
}

func (s *Store) unlinkLocked(target string) string {
	addr, ok := s.d.TargetUser[target]
	if !ok {
		return ""
	}
	delete(s.d.TargetUser, target)
	delete(s.d.Webhooks, target) // a webhook follows the chat's link
	for k := range s.d.Mutes {
		if strings.HasPrefix(k, target+"|") {
			delete(s.d.Mutes, k)
		}
	}
	ts := s.d.Targets[addr]
	for i, t := range ts {
		if t == target {
			ts = append(ts[:i], ts[i+1:]...)
			break
		}
	}
	if len(ts) == 0 {
		delete(s.d.Targets, addr)
	} else {
		s.d.Targets[addr] = ts
	}
	return addr
}

// UnlinkAddress removes every target bound to addr and returns them.
func (s *Store) UnlinkAddress(addr string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := append([]string(nil), s.d.Targets[addr]...)
	for _, t := range ts {
		delete(s.d.TargetUser, t)
		delete(s.d.Webhooks, t)
	}
	delete(s.d.Targets, addr)
	return ts
}

// SetWebhook makes a linked target's alerts also go to url; "" removes it.
func (s *Store) SetWebhook(target, url string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if url == "" {
		delete(s.d.Webhooks, target)
		return
	}
	s.d.Webhooks[target] = url
}

// Webhook returns the URL a target's alerts also go to, if any.
func (s *Store) Webhook(target string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.d.Webhooks[target]
}

// TargetsOf returns the targets bound to addr.
func (s *Store) TargetsOf(addr string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.d.Targets[addr]...)
}

// AddressOf returns the address a target is bound to.
func (s *Store) AddressOf(target string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.d.TargetUser[target]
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

// RememberSource records which package a source key stands for, so a mute
// button pressed later can name it.
func (s *Store) RememberSource(key, pkgPath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Sources[key] = pkgPath
}

// SourceOf returns the package path for a source key.
func (s *Store) SourceOf(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.d.Sources[key]
	return p, ok
}

// MuteSource silences a source in a chat until until.
func (s *Store) MuteSource(target, key string, until time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.d.Mutes[target+"|"+key] = Mute{Source: s.d.Sources[key], Until: until}
}

// UnmuteSource lifts a mute. It reports whether one was active.
func (s *Store) UnmuteSource(target, key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.d.Mutes[target+"|"+key]
	delete(s.d.Mutes, target+"|"+key)
	return ok
}

// UnmuteAll lifts every mute in a chat and returns how many there were.
func (s *Store) UnmuteAll(target string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for k := range s.d.Mutes {
		if strings.HasPrefix(k, target+"|") {
			delete(s.d.Mutes, k)
			n++
		}
	}
	return n
}

// IsMuted reports whether a source is muted in a chat at now. Expired
// mutes are removed.
func (s *Store) IsMuted(target, key string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.d.Mutes[target+"|"+key]
	if !ok {
		return false
	}
	if !now.Before(m.Until) {
		delete(s.d.Mutes, target+"|"+key)
		return false
	}
	return true
}

// MutesOf lists a chat's active mutes, soonest to expire first.
func (s *Store) MutesOf(target string, now time.Time) []Mute {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Mute
	for k, m := range s.d.Mutes {
		if strings.HasPrefix(k, target+"|") && now.Before(m.Until) {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Until.Before(out[j].Until) })
	return out
}

// AddRecent records an alert in an address's inbox, newest first, keeping
// at most MaxRecent. An event already recorded is ignored.
func (s *Store) AddRecent(addr string, r Recent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.d.Recent[addr]
	for _, old := range list {
		if old.Key == r.Key {
			return
		}
	}
	list = append([]Recent{r}, list...)
	if len(list) > MaxRecent {
		list = list[:MaxRecent]
	}
	s.d.Recent[addr] = list
}

// MarkNoticeRead marks a notice in an address's inbox as read.
// NoticeTitle returns the title of a recent notice to addr, if it's known.
func (s *Store) NoticeTitle(addr string, id uint64) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.d.Recent[addr] {
		if r.Kind == "notice" && r.NoticeID == id {
			return r.Title, true
		}
	}
	return "", false
}

func (s *Store) MarkNoticeRead(addr string, id uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, r := range s.d.Recent[addr] {
		if r.Kind == "notice" && r.NoticeID == id {
			s.d.Recent[addr][i].Read = true
		}
	}
}

// Remind reports whether a reminder on topic may go to addr now, and if so
// records it, so the same reminder goes out at most once per every.
func (s *Store) Remind(addr, topic string, now time.Time, every time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.d.Reminded == nil {
		s.d.Reminded = map[string]int64{}
	}
	k := addr + "|" + topic
	if last, ok := s.d.Reminded[k]; ok && now.Sub(time.Unix(last, 0)) < every {
		return false
	}
	s.d.Reminded[k] = now.Unix()
	return true
}

// DropNotice removes a dismissed notice from an address's inbox.
func (s *Store) DropNotice(addr string, id uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filterRecent(addr, func(r Recent) bool { return !(r.Kind == "notice" && r.NoticeID == id) })
}

// DropReadNotices removes every read notice, after the user cleared them.
func (s *Store) DropReadNotices(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filterRecent(addr, func(r Recent) bool { return !(r.Kind == "notice" && r.Read) })
}

func (s *Store) filterRecent(addr string, keep func(Recent) bool) {
	kept := s.d.Recent[addr][:0:0]
	for _, r := range s.d.Recent[addr] {
		if keep(r) {
			kept = append(kept, r)
		}
	}
	s.d.Recent[addr] = kept
}

// RecentOf returns a copy of an address's inbox, newest first.
func (s *Store) RecentOf(addr string) []Recent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Recent(nil), s.d.Recent[addr]...)
}
