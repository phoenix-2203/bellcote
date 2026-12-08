package discord

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"

	"bellcote/relay/internal/state"
)

// fakeAPI records what the bot sends to Discord.
type fakeAPI struct {
	mu      sync.Mutex
	sent    map[string][]string // channel -> messages
	replies []*discordgo.InteractionResponse
}

func (f *fakeAPI) ChannelMessageSend(channelID, content string, _ ...discordgo.RequestOption) (*discordgo.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sent == nil {
		f.sent = map[string][]string{}
	}
	f.sent[channelID] = append(f.sent[channelID], content)
	return &discordgo.Message{}, nil
}

func (f *fakeAPI) InteractionRespond(_ *discordgo.Interaction, r *discordgo.InteractionResponse, _ ...discordgo.RequestOption) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies = append(f.replies, r)
	return nil
}

func (f *fakeAPI) lastReply(t *testing.T) *discordgo.InteractionResponseData {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.replies) == 0 {
		t.Fatal("no reply")
	}
	return f.replies[len(f.replies)-1].Data
}

func newBot(t *testing.T) (*Bot, *fakeAPI, *state.Store) {
	t.Helper()
	st, err := state.Open(filepath.Join(t.TempDir(), "s.json"))
	if err != nil {
		t.Fatal(err)
	}
	api := &fakeAPI{}
	return New(api, Config{
		RealmURL: "https://onyx.testnets.gno.land/r/g1demo/bell/v0",
		PkgPath:  "gno.land/r/g1demo/bell/v0",
		ChainID:  "onyx-1",
		RPC:      "https://rpc.onyx.testnets.gno.land:443",
	}, st), api, st
}

// command builds a /bellcote <sub> interaction. guild is empty for a DM.
func command(sub, channel, guild string, perms int64) *discordgo.Interaction {
	i := &discordgo.Interaction{
		Type:      discordgo.InteractionApplicationCommand,
		ChannelID: channel,
		GuildID:   guild,
		Data: discordgo.ApplicationCommandInteractionData{
			Name: "bellcote",
			Options: []*discordgo.ApplicationCommandInteractionDataOption{
				{Name: sub, Type: discordgo.ApplicationCommandOptionSubCommand},
			},
		},
	}
	if guild != "" {
		i.Member = &discordgo.Member{Permissions: perms}
	}
	return i
}

var hashRe = regexp.MustCompile("```\n([0-9a-f]{64})\n```")

func TestLinkInDM(t *testing.T) {
	b, api, st := newBot(t)
	b.HandleInteraction(command("link", "dm-1", "", 0))

	r := api.lastReply(t)
	if r.Flags&discordgo.MessageFlagsEphemeral == 0 {
		t.Error("link codes must be ephemeral")
	}
	m := hashRe.FindStringSubmatch(r.Content)
	if m == nil {
		t.Fatalf("no hash in reply: %q", r.Content)
	}
	if !strings.Contains(r.Content, "$help&func=LinkChannel&codeHash="+m[1]) {
		t.Errorf("reply should carry the one-click gnoweb link: %q", r.Content)
	}
	if len(r.Content) > maxLen {
		t.Errorf("reply is %d chars, over Discord's limit", len(r.Content))
	}
	if tgt, ok := st.TakePending(m[1], time.Now()); !ok || tgt != "dc:dm-1" {
		t.Errorf("pending target = %q, %v", tgt, ok)
	}
}

func TestServerChannelNeedsManagePermission(t *testing.T) {
	b, api, st := newBot(t)
	b.HandleInteraction(command("link", "chan-9", "guild-1", 0))
	if !strings.Contains(api.lastReply(t).Content, "Only members who can manage") {
		t.Fatalf("a member without permissions must not link: %q", api.lastReply(t).Content)
	}
	b.HandleInteraction(command("link", "chan-9", "guild-1", discordgo.PermissionManageChannels))
	m := hashRe.FindStringSubmatch(api.lastReply(t).Content)
	if m == nil {
		t.Fatal("a channel manager should get a code")
	}
	if tgt, _ := st.TakePending(m[1], time.Now()); tgt != "dc:chan-9" {
		t.Errorf("target = %q", tgt)
	}
}

func TestStatusWatchesStop(t *testing.T) {
	b, api, st := newBot(t)
	b.HandleInteraction(command("status", "dm-2", "", 0))
	if !strings.Contains(api.lastReply(t).Content, "isn't linked") {
		t.Errorf("status before linking: %q", api.lastReply(t).Content)
	}

	st.Link("dc:dm-2", "g1alice")
	st.PutWatch(state.Watch{ID: 4, Owner: "g1alice", PkgPath: "gno.land/r/x/tengen/v3", EventType: "ChallengeCreated", AttrKey: "opponent"})

	b.HandleInteraction(command("status", "dm-2", "", 0))
	if c := api.lastReply(t).Content; !strings.Contains(c, "Linked to `g1alice`") || !strings.Contains(c, "Watches: 1") {
		t.Errorf("status: %q", c)
	}
	b.HandleInteraction(command("watches", "dm-2", "", 0))
	if c := api.lastReply(t).Content; !strings.Contains(c, "ChallengeCreated where opponent is you") {
		t.Errorf("watches: %q", c)
	}
	b.HandleInteraction(command("stop", "dm-2", "", 0))
	if _, ok := st.AddressOf("dc:dm-2"); ok {
		t.Error("stop should unlink the channel")
	}
}

func TestSendDeliversOnlyDiscordTargets(t *testing.T) {
	b, api, _ := newBot(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Drain(ctx)

	b.Send("dc:chan-1", "🔔 Your quest #1 was claimed")
	b.Send("tg:123", "not for Discord")
	b.Send("dc:chan-1", strings.Repeat("x", 3000))

	deadline := time.Now().Add(2 * time.Second)
	for {
		api.mu.Lock()
		n := len(api.sent["chan-1"])
		api.mu.Unlock()
		if n == 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.sent) != 1 || len(api.sent["chan-1"]) != 2 {
		t.Fatalf("sent = %v", api.sent)
	}
	if api.sent["chan-1"][0] != "🔔 Your quest #1 was claimed" {
		t.Errorf("text = %q", api.sent["chan-1"][0])
	}
	if n := len([]rune(api.sent["chan-1"][1])); n > maxLen {
		t.Errorf("long message not truncated: %d", n)
	}
}

func TestIgnoresOtherInteractions(t *testing.T) {
	b, api, _ := newBot(t)
	b.HandleInteraction(&discordgo.Interaction{Type: discordgo.InteractionPing})
	other := command("link", "c", "", 0)
	other.Data = discordgo.ApplicationCommandInteractionData{Name: "somethingelse"}
	b.HandleInteraction(other)
	if len(api.replies) != 0 {
		t.Fatal("should ignore interactions that aren't /bellcote")
	}
}
