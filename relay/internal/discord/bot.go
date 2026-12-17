// Package discord is Bellcote's Discord bot. It offers one slash command,
// /bellcote, with link, status, watches, unmute and stop. Alerts arrive as
// embeds with buttons in the channel a user linked: a DM with the bot, or a
// server channel.
package discord

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/botkit"
	"bellcote/relay/internal/state"
)

// CodeTTL is how long a link code stays valid.
const CodeTTL = botkit.CodeTTL

// Config is what the bot needs to know about the deployment.
type Config = botkit.Config

var commands = botkit.Commands{
	Link: "/bellcote link", Inbox: "/bellcote inbox", Watch: "/bellcote watch",
	Status: "/bellcote status", Watches: "/bellcote watches",
	Unmute: "/bellcote unmute", Stop: "/bellcote stop", Webhook: "/bellcote webhook",
}

// API is the part of a discordgo session the bot uses, so tests can fake it.
type API interface {
	ChannelMessageSendComplex(channelID string, data *discordgo.MessageSend, options ...discordgo.RequestOption) (*discordgo.Message, error)
	InteractionRespond(interaction *discordgo.Interaction, resp *discordgo.InteractionResponse, options ...discordgo.RequestOption) error
}

// Command is the /bellcote slash command.
var Command = &discordgo.ApplicationCommand{
	Name:        "bellcote",
	Description: "Alerts when something on Gno.land needs you",
	Options: []*discordgo.ApplicationCommandOption{
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "link", Description: "Link this channel to your Gno address"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "inbox", Description: "Your latest alerts and notices"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "watch", Description: "Apps you can watch, or any realm by its path", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionString, Name: "realm", Description: "A realm path or gno.land link, like gno.land/r/nym-coogift777/coo"},
		}},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "poke", Description: "Poke a friend on Gno.land", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionString, Name: "address", Description: "Their g1… address"},
			{Type: discordgo.ApplicationCommandOptionString, Name: "message", Description: "A short message (optional)"},
		}},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "status", Description: "Show the linked address and mutes"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "watches", Description: "List the linked address's watches"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "unmute", Description: "Lift every mute in this channel"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "webhook", Description: "Also send this channel's alerts to Slack or any URL", Options: []*discordgo.ApplicationCommandOption{
			{Type: discordgo.ApplicationCommandOptionString, Name: "url", Description: "An https:// webhook URL, or off to remove it"},
		}},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "stop", Description: "Stop alerts in this channel"},
		{Type: discordgo.ApplicationCommandOptionSubCommand, Name: "help", Description: "What Bellcote does"},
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
	msg     *discordgo.MessageSend
}

// New returns a bot using api for Discord calls.
func New(api API, cfg Config, st *state.Store) *Bot {
	return &Bot{api: api, cfg: cfg, st: st, now: time.Now, outbox: make(chan outMsg, 1000)}
}

// Send queues an alert for a Discord target ("dc:<channel ID>"). It never
// blocks for long: if the outbox is full, the alert is dropped and logged.
func (b *Bot) Send(target string, m alert.Message) {
	platform, channel := state.SplitTarget(target)
	if platform != state.Discord || channel == "" {
		log.Printf("discord: not a Discord target: %q", target)
		return
	}
	embed, comps := Render(m, b.now())
	select {
	case b.outbox <- outMsg{channel, &discordgo.MessageSend{Embeds: []*discordgo.MessageEmbed{embed}, Components: comps}}:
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
			if _, err := b.api.ChannelMessageSendComplex(m.channel, m.msg); err != nil {
				log.Printf("discord: send to %s: %v", m.channel, err)
			}
		}
	}
}

// HandleInteraction answers a /bellcote command or a press on a mute button.
func (b *Bot) HandleInteraction(i *discordgo.Interaction) {
	switch i.Type {
	case discordgo.InteractionApplicationCommand:
		data := i.ApplicationCommandData()
		if data.Name != Command.Name || len(data.Options) == 0 {
			return
		}
		sub := data.Options[0]
		if sub.Name == "webhook" {
			arg := ""
			for _, o := range sub.Options {
				if o.Name == "url" {
					arg = o.StringValue()
				}
			}
			b.reply(i, b.webhook(i, arg))
			return
		}
		if sub.Name == "poke" {
			var to, msg string
			for _, o := range sub.Options {
				switch o.Name {
				case "address":
					to = strings.TrimSpace(o.StringValue())
				case "message":
					msg = o.StringValue()
				}
			}
			b.reply(i, botkit.Poke(b.cfg, strings.TrimSpace(to+" "+msg)))
			return
		}
		if sub.Name == "watch" {
			for _, o := range sub.Options {
				if o.Name == "realm" && strings.TrimSpace(o.StringValue()) != "" {
					if _, linked := b.st.AddressOf(state.MakeTarget(state.Discord, i.ChannelID)); !linked {
						b.reply(i, botkit.NotLinked(commands))
					} else {
						b.reply(i, botkit.WatchRealm(b.cfg, o.StringValue()))
					}
					return
				}
			}
		}
		b.reply(i, b.handle(i, sub.Name))
	case discordgo.InteractionMessageComponent:
		b.handleButton(i)
	}
}

// reply answers privately, so link codes stay private in servers.
func (b *Bot) reply(i *discordgo.Interaction, m alert.Message) {
	embed, comps := Render(m, b.now())
	err := b.api.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{
			Embeds:     []*discordgo.MessageEmbed{embed},
			Components: comps,
			Flags:      discordgo.MessageFlagsEphemeral,
		},
	})
	if err != nil {
		log.Printf("discord: respond: %v", err)
	}
}

func (b *Bot) handle(i *discordgo.Interaction, sub string) alert.Message {
	target := state.MakeTarget(state.Discord, i.ChannelID)
	addr, linked := b.st.AddressOf(target)
	if code, ok := botkit.TerminalCode(sub); ok {
		return botkit.TerminalLink(b.cfg, code)
	}
	switch sub {
	case "link":
		if !canManage(i) {
			return noPermission("link it", "You can also link a DM with me instead.")
		}
		m := botkit.StartLink(b.cfg, b.st, target, b.now())
		b.save()
		return m
	case "inbox":
		if !linked {
			return botkit.NotLinked(commands)
		}
		return botkit.Inbox(b.cfg, b.st, addr, b.now())
	case "watch":
		if !linked {
			return botkit.NotLinked(commands)
		}
		return botkit.Suggest(b.cfg, b.st, addr)
	case "status":
		if !linked {
			return botkit.NotLinked(commands)
		}
		return botkit.Status(b.cfg, b.st, target, addr, b.now())
	case "watches":
		if !linked {
			return botkit.NotLinked(commands)
		}
		return botkit.Watches(b.cfg, b.st, addr)
	case "unmute":
		if !canManage(i) {
			return noPermission("change its mutes", "")
		}
		n := b.st.UnmuteAll(target)
		b.save()
		return botkit.Unmuted(n, linked)
	case "stop":
		if !canManage(i) {
			return noPermission("stop its alerts", "")
		}
		if a := b.st.Unlink(target); a != "" {
			b.save()
			return botkit.Stopped(b.cfg, a)
		}
		return botkit.NotLinked(commands)
	}
	return botkit.Help(commands, linked)
}

// webhook sets, shows or removes the channel's webhook. Only people who can
// manage the channel may change it.
func (b *Bot) webhook(i *discordgo.Interaction, arg string) alert.Message {
	target := state.MakeTarget(state.Discord, i.ChannelID)
	_, linked := b.st.AddressOf(target)
	if arg != "" && !canManage(i) {
		return noPermission("change its webhook", "")
	}
	m, changed := botkit.Webhook(commands, b.st, target, arg, linked)
	if changed {
		b.save()
	}
	return m
}

// handleButton runs the mute flow and updates the alert in place.
func (b *Bot) handleButton(i *discordgo.Interaction) {
	id := i.MessageComponentData().CustomID
	if len(id) > 4 && id[:4] == "cmd:" {
		b.reply(i, b.handle(i, id[4:]))
		return
	}
	key, ok := botkit.KeyOf(id)
	if !ok {
		return
	}
	if !canManage(i) {
		b.reply(i, noPermission("mute alerts in it", ""))
		return
	}
	target := state.MakeTarget(state.Discord, i.ChannelID)
	rows, note, ok := botkit.HandleMute(b.st, target, id, b.now())
	if !ok {
		return
	}
	b.save()

	var comps []discordgo.MessageComponent
	var embeds []*discordgo.MessageEmbed
	if i.Message != nil {
		comps, embeds = i.Message.Components, i.Message.Embeds
	}
	comps = replaceControls(comps, key, rows)
	err := b.api.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{Embeds: embeds, Components: comps},
	})
	if err != nil {
		log.Printf("discord: update message: %v", err)
	}
	if note != "" {
		log.Printf("discord: %s (%s)", note, i.ChannelID)
	}
}

// replaceControls drops a source's mute-flow buttons from a message's rows
// and appends the new ones, keeping every other button where it was.
func replaceControls(comps []discordgo.MessageComponent, key string, add [][]botkit.Control) []discordgo.MessageComponent {
	var out []discordgo.MessageComponent
	for _, c := range comps {
		row, ok := c.(*discordgo.ActionsRow)
		if !ok {
			if r, isVal := c.(discordgo.ActionsRow); isVal {
				row, ok = &r, true
			}
		}
		if !ok {
			out = append(out, c)
			continue
		}
		var kept []discordgo.MessageComponent
		for _, rc := range row.Components {
			id := ""
			switch btn := rc.(type) {
			case *discordgo.Button:
				id = btn.CustomID
			case discordgo.Button:
				id = btn.CustomID
			}
			if id == "" || !botkit.OwnsData(id, key) {
				kept = append(kept, rc)
			}
		}
		if len(kept) > 0 {
			out = append(out, &discordgo.ActionsRow{Components: kept})
		}
	}
	for _, r := range add {
		var btns []discordgo.MessageComponent
		for _, c := range r {
			btns = append(btns, &discordgo.Button{Style: discordgo.SecondaryButton, Label: cut(c.Label, maxLabel), CustomID: c.Data})
		}
		out = append(out, &discordgo.ActionsRow{Components: btns})
	}
	return out
}

func noPermission(what, extra string) alert.Message {
	body := "Only members who can manage this channel can " + what + "."
	if extra != "" {
		body += " " + extra
	}
	return alert.Message{Tone: alert.Warning, Icon: "🔒", Title: "Not allowed here", Body: body}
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

// Run connects to Discord, registers /bellcote, and serves commands and
// alerts until ctx ends.
func Run(ctx context.Context, token string, cfg Config, st *state.Store) (*Bot, error) {
	s, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, err
	}
	// Slash commands and buttons arrive as interactions, which need no
	// privileged intents.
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
