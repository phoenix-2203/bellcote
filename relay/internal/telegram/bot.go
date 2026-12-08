// Package telegram is Bellcote's Telegram bot: it hands out link codes,
// answers a few commands, and delivers alerts with Telegram's rate limits.
package telegram

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"bellcote/relay/internal/state"
)

// CodeTTL is how long a link code stays valid.
const CodeTTL = 30 * time.Minute

// Client is a minimal Telegram Bot API client.
type Client struct {
	BaseURL string // https://api.telegram.org/bot<token>
	HTTP    *http.Client
}

// NewClient returns a client for a bot token.
func NewClient(token string) *Client {
	return &Client{BaseURL: "https://api.telegram.org/bot" + token, HTTP: &http.Client{Timeout: 70 * time.Second}}
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// RetryError means Telegram asked us to slow down.
type RetryError struct{ After time.Duration }

func (e *RetryError) Error() string { return fmt.Sprintf("telegram: retry after %s", e.After) }

func (c *Client) call(ctx context.Context, method string, params any, out any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var r apiResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return fmt.Errorf("telegram: decode %s: %w", method, err)
	}
	if !r.OK {
		if r.ErrorCode == http.StatusTooManyRequests || r.Parameters.RetryAfter > 0 {
			return &RetryError{After: time.Duration(r.Parameters.RetryAfter) * time.Second}
		}
		return fmt.Errorf("telegram: %s: %s", method, r.Description)
	}
	if out != nil {
		return json.Unmarshal(r.Result, out)
	}
	return nil
}

// Update is the part of a Telegram update the bot uses.
type Update struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Text string `json:"text"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	} `json:"message"`
}

// GetUpdates long-polls for new updates.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	var out []Update
	err := c.call(ctx, "getUpdates", map[string]any{
		"offset": offset, "timeout": timeoutSec, "allowed_updates": []string{"message"},
	}, &out)
	return out, err
}

// SendMessage sends plain text, without link previews.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string) error {
	return c.call(ctx, "sendMessage", map[string]any{
		"chat_id": chatID, "text": text, "disable_web_page_preview": true,
	}, nil)
}

// Config is what the bot needs to know about the deployment.
type Config struct {
	RealmURL string // gnoweb URL of the bell realm, e.g. https://onyx.testnets.gno.land/r/g1.../bell/v0
	PkgPath  string // e.g. gno.land/r/g1.../bell/v0
	ChainID  string // e.g. onyx-1
	RPC      string // e.g. https://rpc.onyx.testnets.gno.land:443
}

// Bot ties the client, the relay state and an outbox together.
type Bot struct {
	api *Client
	cfg Config
	st  *state.Store
	now func() time.Time

	outbox chan outMsg
	// Telegram allows about 30 messages per second overall and one per
	// second per chat; the outbox paces below both.
	globalGap time.Duration
	chatGap   time.Duration

	mu       sync.Mutex
	lastChat map[int64]time.Time
}

type outMsg struct {
	chat int64
	text string
}

// New returns a bot. Call Run to start it.
func New(api *Client, cfg Config, st *state.Store) *Bot {
	return &Bot{
		api:       api,
		cfg:       cfg,
		st:        st,
		now:       time.Now,
		outbox:    make(chan outMsg, 1000),
		globalGap: 40 * time.Millisecond,
		chatGap:   time.Second,
		lastChat:  map[int64]time.Time{},
	}
}

// Send queues a message for a Telegram target ("tg:<chat ID>"). It never
// blocks the caller for long: if the outbox is full, the message is dropped
// and logged.
func (b *Bot) Send(target, text string) {
	platform, id := state.SplitTarget(target)
	chatID, err := strconv.ParseInt(id, 10, 64)
	if platform != state.Telegram || err != nil {
		log.Printf("telegram: not a Telegram target: %q", target)
		return
	}
	b.send(chatID, text)
}

func (b *Bot) send(chatID int64, text string) {
	select {
	case b.outbox <- outMsg{chatID, text}:
	default:
		log.Printf("telegram: outbox full, dropped message to %d", chatID)
	}
}

func target(chat int64) string {
	return state.MakeTarget(state.Telegram, strconv.FormatInt(chat, 10))
}

// Run polls for commands and drains the outbox until ctx ends.
func (b *Bot) Run(ctx context.Context) {
	go b.drain(ctx)
	var offset int64
	for ctx.Err() == nil {
		updates, err := b.api.GetUpdates(ctx, offset, 30)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("telegram: getUpdates: %v", err)
			sleep(ctx, 3*time.Second)
			continue
		}
		for _, u := range updates {
			offset = u.UpdateID + 1
			if u.Message != nil {
				b.handle(u.Message.Chat.ID, u.Message.Text)
			}
		}
	}
}

func (b *Bot) drain(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-b.outbox:
			b.mu.Lock()
			wait := b.chatGap - b.now().Sub(b.lastChat[m.chat])
			b.mu.Unlock()
			if wait > 0 {
				sleep(ctx, wait)
			}
			for attempt := 0; attempt < 3; attempt++ {
				err := b.api.SendMessage(ctx, m.chat, m.text)
				var re *RetryError
				if err == nil {
					break
				}
				if errorsAs(err, &re) {
					sleep(ctx, re.After)
					continue
				}
				log.Printf("telegram: send to %d: %v", m.chat, err)
				break
			}
			b.mu.Lock()
			b.lastChat[m.chat] = b.now()
			b.mu.Unlock()
			sleep(ctx, b.globalGap)
		}
	}
}

// handle answers one command.
func (b *Bot) handle(chat int64, text string) {
	cmd := strings.ToLower(strings.Fields(text + " ")[0])
	if i := strings.Index(cmd, "@"); i > 0 {
		cmd = cmd[:i] // /start@BellcoteBot in groups
	}
	switch cmd {
	case "/start", "/link":
		b.send(chat, b.startLink(chat))
	case "/status":
		b.send(chat, b.status(chat))
	case "/watches":
		b.send(chat, b.watches(chat))
	case "/stop":
		if addr := b.st.Unlink(target(chat)); addr != "" {
			b.save()
			b.send(chat, "Stopped. This chat will no longer get alerts for "+addr+".\nTo remove the link on chain as well, call Unlink() on "+b.cfg.PkgPath+".")
		} else {
			b.send(chat, "This chat isn't linked. Send /start to link it.")
		}
	default:
		b.send(chat, helpText)
	}
}

const helpText = `Bellcote tells you when something on Gno.land needs you.

/start: link this chat to your Gno address
/status: show the linked address
/watches: list your watches
/stop: stop alerts in this chat`

func (b *Bot) startLink(chat int64) string {
	code := randomCode()
	sum := sha256.Sum256([]byte(code))
	hash := hex.EncodeToString(sum[:])
	b.st.AddPending(hash, target(chat), b.now().Add(CodeTTL))
	b.save()

	callURL := b.cfg.RealmURL + "$help&func=LinkChannel&codeHash=" + hash
	return "Let's link this chat to your Gno address.\n\n" +
		"Call LinkChannel on Bellcote with this code hash, signed by your wallet:\n\n" +
		hash + "\n\n" +
		"One click (opens the call form with the hash filled in):\n" + callURL + "\n\n" +
		"Or with gnokey:\n" +
		"gnokey maketx call -pkgpath " + b.cfg.PkgPath + " -func LinkChannel -args " + hash +
		" -gas-fee 20000ugnot -gas-wanted 10000000 -chainid " + b.cfg.ChainID + " -remote " + b.cfg.RPC + " YOURKEY\n\n" +
		"The code expires in 30 minutes. I'll confirm here as soon as the transaction lands."
}

func (b *Bot) status(chat int64) string {
	addr, ok := b.st.AddressOf(target(chat))
	if !ok {
		return "This chat isn't linked yet. Send /start."
	}
	n := len(b.st.WatchesOf(addr))
	return fmt.Sprintf("Linked to %s\nWatches: %d\nInbox: %s:u/%s", addr, n, b.cfg.RealmURL, addr)
}

func (b *Bot) watches(chat int64) string {
	addr, ok := b.st.AddressOf(target(chat))
	if !ok {
		return "This chat isn't linked yet. Send /start."
	}
	ws := b.st.WatchesOf(addr)
	if len(ws) == 0 {
		return "No watches yet. Add one by calling AddWatch(pkgPath, eventType, attrKey) on " + b.cfg.PkgPath + "."
	}
	var sb strings.Builder
	sb.WriteString("Your watches:\n")
	for _, w := range ws {
		match := "every " + w.EventType
		if w.AttrKey != "" {
			match = w.EventType + " where " + w.AttrKey + " is you"
		}
		fmt.Fprintf(&sb, "#%d %s: %s\n", w.ID, w.PkgPath, match)
	}
	return sb.String()
}

func (b *Bot) save() {
	if err := b.st.Save(); err != nil {
		log.Printf("state: save: %v", err)
	}
}

func randomCode() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf[:])
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
