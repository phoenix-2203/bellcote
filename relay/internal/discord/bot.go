// Package discord is Bellcote's Discord bot. It offers one slash command,
// /bellcote, with link, status, watches and stop. Alerts go to the channel a
// user linked: a DM with the bot, or a server channel.
package discord

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"bellcote/relay/internal/state"
)

// CodeTTL is how long a link code stays valid.
const CodeTTL = 30 * time.Minute

// maxLen is Discord's message length limit.
const maxLen = 2000

// Config is what the bot needs to know about the deployment.
type Config struct {
	RealmURL string // gnoweb URL of the bell realm
	PkgPath  string // e.g. gno.land/r/g1.../bell/v0
	ChainID  string // e.g. onyx-1
	RPC      string // e.g. https://rpc.onyx.testnets.gno.land:443
}

// API is the part of a discordgo session the bot uses, so tests can fake it.
type API interface {
	ChannelMessageSend(channelID string, content string, options ...discordgo.RequestOption) (*discordgo.Message, error)
	InteractionRespond(interaction *discordgo.Interaction, resp *discordgo.InteractionResponse, options ...discordgo.RequestOption) error
}

// Command is the /bellcote slash command.
var Command = &discordgo.ApplicationCommand{
	Name:        "bellcote",
	Description: "Alerts when something on Gno.land needs you",
	Options: []*discordgo.ApplicationCommandOption{
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "link", Description: "Link this channel to your Gno address"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "status", Description: "Show the address linked to this channel"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "watches", Description: "List the linked address's watches"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "stop", Description: "Stop alerts in this channel"},
	},
}

// Bot handles commands and delivers alerts.
type Bot struct {
	api    API
	cfg    Config
	st     *state.Store
	now    func() time.Time
	outbox chan outMsg
}

type outMsg struct {
	channel string
	text    string
}

// New returns a bot using api for Discord calls.
func New(api API, cfg Config, st *state.Store) *Bot {
	return &Bot{api: api, cfg: cfg, st: st, now: time.Now, outbox: make(chan outMsg, 1000)}
}

// Send queues a message for a Discord target ("dc:<channel ID>"). It never
// blocks for long: if the outbox is full, the message is dropped and logged.
func (b *Bot) Send(target, text string) {
	platform, channel := state.SplitTarget(target)
	if platform != state.Discord || channel == "" {
		log.Printf("discord: not a Discord target: %q", target)
		return
	}
	select {
	case b.outbox <- outMsg{channel, text}:
	default:
		log.Printf("discord: outbox full, dropped message to %s", channel)
	}
}

// Drain sends queued messages until ctx ends. discordgo waits out Discord's
// rate limits itself.
func (b *Bot) Drain(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case m := <-b.outbox:
			if _, err := b.api.ChannelMessageSend(m.channel, truncate(m.text)); err != nil {
				log.Printf("discord: send to %s: %v", m.channel, err)
			}
		}
	}
}

// HandleInteraction answers a /bellcote command. Replies are visible only to
// the person who ran the command, so link codes stay private in servers.
func (b *Bot) HandleInteraction(i *discordgo.Interaction) {
	if i.Type != discordgo.InteractionApplicationCommand {
		return
	}
	data := i.ApplicationCommandData()
	if data.Name != Command.Name || len(data.Options) == 0 {
		return
	}
	reply := b.handle(i, data.Options[0].Name)
	err := b.api.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Content: truncate(reply), Flags: discordgo.MessageFlagsEphemeral},
	})
	if err != nil {
		log.Printf("discord: respond: %v", err)
	}
}

func (b *Bot) handle(i *discordgo.Interaction, sub string) string {
	target := state.MakeTarget(state.Discord, i.ChannelID)
	switch sub {
	case "link":
		if !canManage(i) {
			return "Only members who can manage this channel can link it. You can also link a DM with me instead."
		}
		return b.startLink(target)
	case "status":
		addr, ok := b.st.AddressOf(target)
		if !ok {
			return "This channel isn't linked yet. Run `/bellcote link`."
		}
		return fmt.Sprintf("Linked to `%s`\nWatches: %d\nInbox: %s:u/%s", addr, len(b.st.WatchesOf(addr)), b.cfg.RealmURL, addr)
	case "watches":
		addr, ok := b.st.AddressOf(target)
		if !ok {
			return "This channel isn't linked yet. Run `/bellcote link`."
		}
		ws := b.st.WatchesOf(addr)
		if len(ws) == 0 {
			return "No watches yet. Add one by calling `AddWatch(pkgPath, eventType, attrKey)` on `" + b.cfg.PkgPath + "`."
		}
		var sb strings.Builder
		sb.WriteString("Your watches:\n")
		for _, w := range ws {
			match := "every " + w.EventType
			if w.AttrKey != "" {
				match = w.EventType + " where " + w.AttrKey + " is you"
			}
			fmt.Fprintf(&sb, "#%d `%s`: %s\n", w.ID, w.PkgPath, match)
		}
		return sb.String()
	case "stop":
		if !canManage(i) {
			return "Only members who can manage this channel can stop its alerts."
		}
		if addr := b.st.Unlink(target); addr != "" {
			b.save()
			return "Stopped. This channel will no longer get alerts for `" + addr + "`.\nTo remove the link on chain as well, call `Unlink()` on `" + b.cfg.PkgPath + "`."
		}
		return "This channel isn't linked. Run `/bellcote link` to link it."
	}
	return "Unknown command."
}

func (b *Bot) startLink(target string) string {
	code := randomCode()
	sum := sha256.Sum256([]byte(code))
	hash := hex.EncodeToString(sum[:])
	b.st.AddPending(hash, target, b.now().Add(CodeTTL))
	b.save()

	return "Let's link this channel to your Gno address. Call `LinkChannel` on Bellcote with this code hash, signed by your wallet:\n" +
		"```\n" + hash + "\n```\n" +
		"One click (opens the call form with the hash filled in):\n<" + b.cfg.RealmURL + "$help&func=LinkChannel&codeHash=" + hash + ">\n\n" +
		"Or with gnokey:\n```\ngnokey maketx call -pkgpath " + b.cfg.PkgPath + " -func LinkChannel -args " + hash +
		" -gas-fee 20000ugnot -gas-wanted 10000000 -chainid " + b.cfg.ChainID + " -remote " + b.cfg.RPC + " YOURKEY\n```\n" +
		"The code expires in 30 minutes. I'll confirm in this channel as soon as the transaction lands."
}

// canManage allows DMs, and server members with Manage Channels or Administrator.
func canManage(i *discordgo.Interaction) bool {
	if i.GuildID == "" {
		return true
	}
	if i.Member == nil {
		return false
	}
	p := i.Member.Permissions
	return p&discordgo.PermissionAdministrator != 0 || p&discordgo.PermissionManageChannels != 0
}

func (b *Bot) save() {
	if err := b.st.Save(); err != nil {
		log.Printf("state: save: %v", err)
	}
}

func truncate(s string) string {
	if r := []rune(s); len(r) > maxLen {
		return string(r[:maxLen-1]) + "…"
	}
	return s
}

func randomCode() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf[:])
}

// Run connects to Discord, registers /bellcote, and serves commands and
// alerts until ctx ends.
func Run(ctx context.Context, token string, cfg Config, st *state.Store) (*Bot, error) {
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}
	// Slash commands arrive as interactions, which need no privileged intents.
	s.Identify.Intents = discordgo.IntentsGuilds
	b := New(s, cfg, st)
	s.AddHandler(func(_ *discordgo.Session, ic *discordgo.InteractionCreate) {
		b.HandleInteraction(ic.Interaction)
	})
	if err := s.Open(); err != nil {
		return nil, fmt.Errorf("discord: connect: %w", err)
	}
	if _, err := s.ApplicationCommandBulkOverwrite(s.State.User.ID, "", []*discordgo.ApplicationCommand{Command}); err != nil {
		s.Close()
		return nil, fmt.Errorf("discord: register /bellcote: %w", err)
	}
	log.Printf("discord: connected as %s, /bellcote registered", s.State.User.Username)
	go b.Drain(ctx)
	go func() {
		<-ctx.Done()
		s.Close()
	}()
	return b, nil
}
