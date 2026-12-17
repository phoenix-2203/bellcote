// Package telegram is Bellcote's Telegram bot: it hands out link codes,
// answers commands, renders alerts as cards with buttons, handles the mute
// button, and paces delivery under Telegram's rate limits.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/botkit"
	"bellcote/relay/internal/state"
)

// CodeTTL is how long a link code stays valid.
const CodeTTL = botkit.CodeTTL

// Config is what the bot needs to know about the deployment.
type Config = botkit.Config

// commands are the Telegram spellings of the bot's commands.
var commands = botkit.Commands{Link: "/start", Inbox: "/inbox", Watch: "/watch", Status: "/status", Watches: "/watches", Unmute: "/unmute", Stop: "/stop", Webhook: "/webhook"}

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

// Chat is a Telegram chat.
type Chat struct {
	ID int64 `json:"id"`
}

// Message is the part of a Telegram message the bot uses.
type Message struct {
	MessageID   int64     `json:"message_id"`
	Text        string    `json:"text"`
	Chat        Chat      `json:"chat"`
	ReplyMarkup *Keyboard `json:"reply_markup,omitempty"`
}

// CallbackQuery is a press on an inline button.
type CallbackQuery struct {
	ID      string   `json:"id"`
	Data    string   `json:"data"`
	Message *Message `json:"message"`
}

// Update is the part of a Telegram update the bot uses.
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message,omitempty"`
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
}

// Keyboard is an inline keyboard.
type Keyboard struct {
	Rows [][]KeyButton `json:"inline_keyboard"`
}

// KeyButton opens a URL or sends callback data back to the bot.
type KeyButton struct {
	Text         string `json:"text"`
	URL          string `json:"url,omitempty"`
	CallbackData string `json:"callback_data,omitempty"`
}

// GetUpdates long-polls for new updates.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	var out []Update
	err := c.call(ctx, "getUpdates", map[string]any{
		"offset": offset, "timeout": timeoutSec, "allowed_updates": []string{"message", "callback_query"},
	}, &out)
	return out, err
}

// SendMessage sends an HTML message, without link previews.
func (c *Client) SendMessage(ctx context.Context, chatID int64, html string, kb *Keyboard) error {
	p := map[string]any{
		"chat_id": chatID, "text": html, "parse_mode": "HTML",
		"link_preview_options": map[string]any{"is_disabled": true},
	}
	if kb != nil && len(kb.Rows) > 0 {
		p["reply_markup"] = kb
	}
	return c.call(ctx, "sendMessage", p, nil)
}

// EditKeyboard replaces the buttons under a message.
func (c *Client) EditKeyboard(ctx context.Context, chatID, messageID int64, kb Keyboard) error {
	return c.call(ctx, "editMessageReplyMarkup", map[string]any{
		"chat_id": chatID, "message_id": messageID, "reply_markup": kb,
	}, nil)
}

// SetCommands registers the bot's commands, so Telegram suggests them when
// someone types "/".
func (c *Client) SetCommands(ctx context.Context, cmds []BotCommand) error {
	return c.call(ctx, "setMyCommands", map[string]any{"commands": cmds}, nil)
}

// SetDescriptions sets the text people see before they start the bot (up to
// 512 characters) and on its profile (up to 120).
func (c *Client) SetDescriptions(ctx context.Context, long, short string) error {
	if err := c.call(ctx, "setMyDescription", map[string]any{"description": long}, nil); err != nil {
		return err
	}
	return c.call(ctx, "setMyShortDescription", map[string]any{"short_description": short}, nil)
}

// Description is shown in an empty chat, above the Start button.
func Description(chainID string) string {
	where := "Runs on Gno.land mainnet."
	if net := alert.Network(chainID); net != "Gno.land" {
		where = "Runs on the Gno.land " + net + " testnet."
	}
	return description + where + " Free and open source."
}

const description = "Bellcote tells you when something on Gno.land needs you: a game challenge, a claimed bounty, a payment, a notice from an app you use.\n\n" +
	"Link your wallet with one approval, pick the apps to watch, and alerts arrive here within seconds. " +
	"Each one has buttons to open the app, mark it read or mute it.\n\n"

// ShortDescription is shown on the bot's profile and when it's shared.
const ShortDescription = "Alerts from Gno.land: challenges, payments and notices from the apps you use, within seconds."

// BotCommand is one entry in the command menu.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// menu is what Telegram shows when someone types "/".
var menu = []BotCommand{
	{"start", "Link this chat to your Gno address"},
	{"inbox", "Your latest alerts and notices"},
	{"watch", "Apps to watch, or /watch <realm path>"},
	{"poke", "Poke a friend: /poke <address> <message>"},
	{"status", "Show the linked address and mutes"},
	{"watches", "List your watches"},
	{"unmute", "Lift every mute in this chat"},
	{"webhook", "Also send alerts to Slack or any URL"},
	{"stop", "Stop alerts in this chat"},
	{"help", "What Bellcote does"},
}

// AnswerCallback shows a short toast to the person who pressed a button.
func (c *Client) AnswerCallback(ctx context.Context, id, text string) error {
	return c.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": text}, nil)
}

// Bot ties the client, the relay state and an outbox together.
type Bot struct {
	api *Client
	cfg Config
	st  *state.Store
	now func() time.Time

	// Each chat has its own queue and chats take turns, so one busy chat
	// can't hold up or crowd out the others. Telegram allows about 30
	// messages per second overall and one per second per chat; sending
	// paces below both.
	globalGap time.Duration
	chatGap   time.Duration
	perChat   int // most messages one chat may have waiting
	maxTotal  int // most messages waiting across all chats

	mu       sync.Mutex
	lastChat map[int64]time.Time
	pending  map[int64][]outMsg
	turns    []int64 // chats with messages waiting, in turn order
	total    int
	wake     chan struct{}
}

type outMsg struct {
	chat int64
	html string
	kb   *Keyboard
}

// New returns a bot. Call Run to start it.
func New(api *Client, cfg Config, st *state.Store) *Bot {
	return &Bot{
		api:       api,
		cfg:       cfg,
		st:        st,
		now:       time.Now,
		globalGap: 40 * time.Millisecond,
		chatGap:   time.Second,
		perChat:   60,
		maxTotal:  20000,
		lastChat:  map[int64]time.Time{},
		pending:   map[int64][]outMsg{},
		wake:      make(chan struct{}, 1),
	}
}

// Send queues an alert for a Telegram target ("tg:<chat ID>"). It never
// blocks. A chat may have up to 60 messages waiting (a minute of sending);
// beyond that its newest are dropped and logged, so a flood in one chat
// never delays or drops anyone else's alerts.
func (b *Bot) Send(target string, m alert.Message) {
	platform, id := state.SplitTarget(target)
	chatID, err := strconv.ParseInt(id, 10, 64)
	if platform != state.Telegram || err != nil {
		log.Printf("telegram: not a Telegram target: %q", target)
		return
	}
	b.send(chatID, m)
}

func (b *Bot) send(chatID int64, m alert.Message) {
	html, kb := Render(m)
	b.enqueue(outMsg{chatID, html, kb})
}

func (b *Bot) enqueue(m outMsg) {
	b.mu.Lock()
	q := b.pending[m.chat]
	switch {
	case len(q) >= b.perChat:
		b.mu.Unlock()
		log.Printf("telegram: %d already has %d messages waiting, dropped one", m.chat, len(q))
		return
	case b.total >= b.maxTotal:
		b.mu.Unlock()
		log.Printf("telegram: %d messages waiting in all, dropped one to %d", b.total, m.chat)
		return
	}
	if len(q) == 0 {
		b.turns = append(b.turns, m.chat)
	}
	b.pending[m.chat] = append(q, m)
	b.total++
	b.mu.Unlock()
	select {
	case b.wake <- struct{}{}:
	default:
	}
}

// next takes the message of the first chat in turn that may be sent to now,
// or says how long until one may be. ok is false when nothing is waiting.
func (b *Bot) next() (m outMsg, wait time.Duration, ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.turns) == 0 {
		return outMsg{}, 0, false
	}
	now := b.now()
	wait = -1
	for i, chat := range b.turns {
		w := b.chatGap - now.Sub(b.lastChat[chat])
		if w > 0 {
			if wait < 0 || w < wait {
				wait = w
			}
			continue
		}
		q := b.pending[chat]
		m, q = q[0], q[1:]
		b.total--
		b.turns = append(b.turns[:i:i], b.turns[i+1:]...)
		if len(q) > 0 {
			b.pending[chat] = q
			b.turns = append(b.turns, chat) // back of the line
		} else {
			delete(b.pending, chat)
		}
		return m, 0, true
	}
	return outMsg{}, wait, true
}

func target(chat int64) string {
	return state.MakeTarget(state.Telegram, strconv.FormatInt(chat, 10))
}

// Run polls for commands and button presses, and drains the outbox, until
// ctx ends.
func (b *Bot) Run(ctx context.Context) {
	go b.drain(ctx)
	if err := b.api.SetCommands(ctx, menu); err != nil {
		log.Printf("telegram: set command menu: %v", err)
	}
	if err := b.api.SetDescriptions(ctx, Description(b.cfg.ChainID), ShortDescription); err != nil {
		log.Printf("telegram: set descriptions: %v", err)
	}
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
			switch {
			case u.Message != nil:
				b.handle(u.Message.Chat.ID, u.Message.Text)
			case u.CallbackQuery != nil:
				b.handleCallback(ctx, u.CallbackQuery)
			}
		}
	}
}

func (b *Bot) drain(ctx context.Context) {
	for ctx.Err() == nil {
		m, wait, ok := b.next()
		if !ok { // nothing waiting
			select {
			case <-ctx.Done():
				return
			case <-b.wake:
			}
			continue
		}
		if wait > 0 { // every waiting chat was just sent to
			select {
			case <-ctx.Done():
				return
			case <-b.wake:
			case <-time.After(wait):
			}
			continue
		}
		for attempt := 0; attempt < 3; attempt++ {
			err := b.api.SendMessage(ctx, m.chat, m.html, m.kb)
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

// handle answers one command.
func (b *Bot) handle(chat int64, text string) {
	cmd := strings.ToLower(strings.Fields(text + " ")[0])
	if i := strings.Index(cmd, "@"); i > 0 {
		cmd = cmd[:i] // /start@BellcoteBot in groups
	}
	t := target(chat)
	addr, linked := b.st.AddressOf(t)
	if code, ok := botkit.TerminalCode(strings.TrimPrefix(cmd, "/")); ok {
		b.send(chat, botkit.TerminalLink(b.cfg, code))
		return
	}
	switch cmd {
	case "/start", "/link":
		if cmd == "/start" && !linked {
			b.send(chat, botkit.SampleAlert(b.cfg))
		}
		m := botkit.StartLink(b.cfg, b.st, t, b.now())
		b.save()
		b.send(chat, m)
	case "/inbox":
		if !linked {
			b.send(chat, botkit.NotLinked(commands))
			return
		}
		b.send(chat, botkit.Inbox(b.cfg, b.st, addr, b.now()))
	case "/watch":
		if !linked {
			b.send(chat, botkit.NotLinked(commands))
			return
		}
		if arg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), strings.Fields(text + " ")[0])); arg != "" {
			b.send(chat, botkit.WatchRealm(b.cfg, arg))
			return
		}
		b.send(chat, botkit.Suggest(b.cfg, b.st, addr))
	case "/poke":
		arg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), strings.Fields(text + " ")[0]))
		b.send(chat, botkit.Poke(b.cfg, arg))
	case "/status":
		if !linked {
			b.send(chat, botkit.NotLinked(commands))
			return
		}
		b.send(chat, botkit.Status(b.cfg, b.st, t, addr, b.now()))
	case "/watches":
		if !linked {
			b.send(chat, botkit.NotLinked(commands))
			return
		}
		b.send(chat, botkit.Watches(b.cfg, b.st, addr))
	case "/unmute":
		n := b.st.UnmuteAll(t)
		b.save()
		b.send(chat, botkit.Unmuted(n, linked))
	case "/webhook":
		arg := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(text), strings.Fields(text + " ")[0]))
		m, changed := botkit.Webhook(commands, b.st, t, arg, linked)
		if changed {
			b.save()
		}
		b.send(chat, m)
	case "/stop":
		if a := b.st.Unlink(t); a != "" {
			b.save()
			b.send(chat, botkit.Stopped(b.cfg, a))
			return
		}
		b.send(chat, botkit.NotLinked(commands))
	default:
		b.send(chat, botkit.Help(commands, linked))
	}
}

// handleCallback runs the mute flow from the buttons under an alert:
// Mute asks how long, a choice mutes, and Unmute lifts it.
func (b *Bot) handleCallback(ctx context.Context, q *CallbackQuery) {
	if q.Message == nil {
		b.answer(ctx, q.ID, "")
		return
	}
	chat := q.Message.Chat.ID
	if cmd, ok := strings.CutPrefix(q.Data, "cmd:"); ok {
		b.answer(ctx, q.ID, "")
		if cmd == "link" {
			cmd = "start"
		}
		b.handle(chat, "/"+cmd)
		return
	}
	key, _ := botkit.KeyOf(q.Data)
	rows, note, ok := botkit.HandleMute(b.st, target(chat), q.Data, b.now())
	if !ok {
		b.answer(ctx, q.ID, "")
		return
	}
	b.save()
	if kb := q.Message.ReplyMarkup; kb != nil {
		kb.Rows = replaceControls(kb.Rows, key, rows)
		if err := b.api.EditKeyboard(ctx, chat, q.Message.MessageID, *kb); err != nil {
			log.Printf("telegram: edit keyboard: %v", err)
		}
	}
	b.answer(ctx, q.ID, note)
}

// replaceControls drops a source's mute-flow buttons from a keyboard and
// appends the new ones, keeping every other button where it was.
func replaceControls(rows [][]KeyButton, key string, add [][]botkit.Control) [][]KeyButton {
	var out [][]KeyButton
	for _, row := range rows {
		var kept []KeyButton
		for _, btn := range row {
			if btn.CallbackData == "" || !botkit.OwnsData(btn.CallbackData, key) {
				kept = append(kept, btn)
			}
		}
		if len(kept) > 0 {
			out = append(out, kept)
		}
	}
	for _, row := range add {
		var r []KeyButton
		for _, c := range row {
			r = append(r, KeyButton{Text: c.Label, CallbackData: c.Data})
		}
		out = append(out, r)
	}
	return out
}

func (b *Bot) answer(ctx context.Context, id, text string) {
	if err := b.api.AnswerCallback(ctx, id, text); err != nil {
		log.Printf("telegram: answer callback: %v", err)
	}
}

func (b *Bot) save() {
	if err := b.st.Save(); err != nil {
		log.Printf("state: save: %v", err)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
