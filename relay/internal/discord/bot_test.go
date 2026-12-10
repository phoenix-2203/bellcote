package discord

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bwmarrin/discordgo"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/state"
)

// fakeAPI records what the bot sends to Discord.
type fakeAPI struct {
	mu      sync.Mutex
	sent    map[string][]*discordgo.MessageSend // channel -> messages
	replies []*discordgo.InteractionResponse
}

func (f *fakeAPI) ChannelMessageSendComplex(channelID string, m *discordgo.MessageSend, _ ...discordgo.RequestOption) (*discordgo.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sent == nil {
		f.sent = map[string][]*discordgo.MessageSend{}
	}
	f.sent[channelID] = append(f.sent[channelID], m)
	return &discordgo.Message{}, nil
}

func (f *fakeAPI) InteractionRespond(_ *discordgo.Interaction, r *discordgo.InteractionResponse, _ ...discordgo.RequestOption) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies = append(f.replies, r)
	return nil
}

func (f *fakeAPI) last(t *testing.T) *discordgo.InteractionResponse {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.replies) == 0 {
		t.Fatal("no reply")
	}
	return f.replies[len(f.replies)-1]
}

// text flattens a reply's embed for matching.
func (f *fakeAPI) text(t *testing.T) string {
	r := f.last(t)
	e := r.Data.Embeds[0]
	s := e.Title + "\n" + e.Description
	for _, fl := range e.Fields {
		s += "\n" + fl.Name + ": " + fl.Value
	}
	return s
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

var codeRe = regexp.MustCompile(`'([0-9a-f]{32}):YOURADDRESS'`)

func TestLinkInDM(t *testing.T) {
	b, api, st := newBot(t)
	b.HandleInteraction(command("link", "dm-1", "", 0))

	r := api.last(t)
	if r.Data.Flags&discordgo.MessageFlagsEphemeral == 0 {
		t.Error("link codes must be ephemeral")
	}
	e := r.Data.Embeds[0]
	if !strings.Contains(e.Title, "Link this chat") || e.Color != alert.Info.Color() {
		t.Errorf("embed title/colour = %q / %x", e.Title, e.Color)
	}
	m := termCode(r.Data.Components)
	if m == nil {
		t.Fatalf("no Use the terminal button with a code: %+v", r.Data.Components)
	}
	if strings.Contains(e.Description, "gnokey") {
		t.Errorf("the command should come only on request: %q", e.Description)
	}
	row := r.Data.Components[0].(discordgo.ActionsRow)
	btn := row.Components[0].(discordgo.Button)
	if btn.Style != discordgo.LinkButton || !strings.HasSuffix(btn.URL, "$help&func=LinkChannel") || strings.Contains(btn.URL, m[1]) {
		t.Errorf("sign button = %+v", btn)
	}
	if tgt, ok := st.TakePending(m[1], time.Now()); !ok || tgt != "dc:dm-1" {
		t.Errorf("pending target = %q, %v", tgt, ok)
	}
}

func TestServerChannelNeedsManagePermission(t *testing.T) {
	b, api, st := newBot(t)
	b.HandleInteraction(command("link", "chan-9", "guild-1", 0))
	if !strings.Contains(api.text(t), "Only members who can manage") {
		t.Fatalf("a member without permissions must not link: %q", api.text(t))
	}
	b.HandleInteraction(command("link", "chan-9", "guild-1", discordgo.PermissionManageChannels))
	m := termCode(api.last(t).Data.Components)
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
	if !strings.Contains(api.text(t), "isn't linked") {
		t.Errorf("status before linking: %q", api.text(t))
	}

	st.Link("dc:dm-2", "g1alice")
	st.PutWatch(state.Watch{ID: 4, Owner: "g1alice", PkgPath: "gno.land/r/x/tengen/v3", EventType: "ChallengeCreated", AttrKey: "opponent"})

	b.HandleInteraction(command("status", "dm-2", "", 0))
	if c := api.text(t); !strings.Contains(c, "Address: `g1alice`") || !strings.Contains(c, "Watches: 1") {
		t.Errorf("status: %q", c)
	}
	b.HandleInteraction(command("watches", "dm-2", "", 0))
	if c := api.text(t); !strings.Contains(c, "#4 · x/tengen/v3: Challenge created, when you're the opponent") {
		t.Errorf("watches: %q", c)
	}
	b.HandleInteraction(command("stop", "dm-2", "", 0))
	if _, ok := st.AddressOf("dc:dm-2"); ok {
		t.Error("stop should unlink the channel")
	}
}

func TestSendRendersEmbedsWithButtons(t *testing.T) {
	b, api, _ := newBot(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go b.Drain(ctx)

	b.Send("dc:chan-1", alert.Message{
		Title:    "Challenge created",
		Context:  "tengen/v3 · you're the opponent",
		Fields:   []alert.Field{{Name: "Game ID", Value: "23"}, {Name: "Creator", Value: "g1xh3nh…8d6al", Code: true}},
		Buttons:  []alert.Button{{Label: "Open tengen/v3", URL: "https://onyx.testnets.gno.land/r/x/tengen/v3"}},
		Footer:   "Onyx · block 1,739,909",
		MuteKey:  "abc123",
		MuteName: "tengen/v3",
	})
	b.Send("tg:123", alert.Message{Title: "not for Discord"})
	b.Send("dc:chan-1", alert.Message{Title: strings.Repeat("x", 300), Body: "*bold* @everyone"})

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
	first := api.sent["chan-1"][0]
	e := first.Embeds[0]
	if e.Title != "🔔  Challenge created" || e.Color != alert.Action.Color() || e.Footer.Text != "Bellcote · Onyx · block 1,739,909" {
		t.Errorf("embed = %+v", e)
	}
	if e.Fields[1].Value != "`g1xh3nh…8d6al`" || !e.Fields[0].Inline {
		t.Errorf("fields = %+v %+v", e.Fields[0], e.Fields[1])
	}
	row := first.Components[0].(discordgo.ActionsRow)
	mute := row.Components[1].(discordgo.Button)
	if mute.CustomID != "mute:abc123" || mute.Label != "🔕 Mute tengen/v3" {
		t.Errorf("mute button = %+v", mute)
	}
	second := api.sent["chan-1"][1].Embeds[0]
	if n := len([]rune(second.Title)); n > maxTitle {
		t.Errorf("title not cut: %d", n)
	}
	if second.Description != `\*bold\* @`+"​"+`everyone` {
		t.Errorf("realm text must not ping or format: %q", second.Description)
	}
}

func press(id string, comps []discordgo.MessageComponent) *discordgo.Interaction {
	return &discordgo.Interaction{
		Type:      discordgo.InteractionMessageComponent,
		ChannelID: "chan-1",
		Data:      discordgo.MessageComponentInteractionData{CustomID: id},
		Message:   &discordgo.Message{Embeds: []*discordgo.MessageEmbed{{Title: "🔔  Challenge created"}}, Components: comps},
	}
}

func TestMuteAsksHowLongThenSilences(t *testing.T) {
	b, api, st := newBot(t)
	st.RememberSource("abc123", "gno.land/r/x/tengen/v3")
	start := []discordgo.MessageComponent{&discordgo.ActionsRow{Components: []discordgo.MessageComponent{
		&discordgo.Button{Style: discordgo.LinkButton, Label: "Open", URL: "https://x"},
		&discordgo.Button{Style: discordgo.SecondaryButton, Label: "🔕 Mute x/tengen/v3", CustomID: "mute:abc123"},
	}}}

	b.HandleInteraction(press("mute:abc123", start))
	r := api.last(t)
	if r.Type != discordgo.InteractionResponseUpdateMessage || len(r.Data.Embeds) != 1 {
		t.Fatalf("should update the alert in place: %+v", r)
	}
	if st.IsMuted("dc:chan-1", "abc123", time.Now()) {
		t.Fatal("pressing mute should only ask how long")
	}
	ids := func(comps []discordgo.MessageComponent) (out []string) {
		for _, c := range comps {
			for _, rc := range c.(*discordgo.ActionsRow).Components {
				btn := rc.(*discordgo.Button)
				out = append(out, btn.CustomID+"|"+btn.URL)
			}
		}
		return out
	}
	want := "[|https://x mf:abc123:1h| mf:abc123:8h| mf:abc123:1d| mf:abc123:1w| mc:abc123|]"
	if got := fmt.Sprint(ids(r.Data.Components)); got != want {
		t.Fatalf("picker = %s\nwant %s", got, want)
	}

	b.HandleInteraction(press("mf:abc123:1w", r.Data.Components))
	if !st.IsMuted("dc:chan-1", "abc123", time.Now().Add(6*24*time.Hour)) {
		t.Fatal("a week's mute should last a week")
	}
	r = api.last(t)
	last := r.Data.Components[len(r.Data.Components)-1].(*discordgo.ActionsRow).Components[0].(*discordgo.Button)
	if last.CustomID != "unmute:abc123" || last.Label != "🔔 Unmute x/tengen/v3 · muted 1 week" {
		t.Errorf("unmute button = %+v", last)
	}

	b.HandleInteraction(press("unmute:abc123", r.Data.Components))
	if st.IsMuted("dc:chan-1", "abc123", time.Now()) {
		t.Fatal("unmute should lift the mute")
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

func TestCommandButtons(t *testing.T) {
	b, api, st := newBot(t)
	st.Link("dc:chan-1", "g1alice")
	b.HandleInteraction(command("status", "chan-1", "", 0))
	var found bool
	for _, c := range api.last(t).Data.Components {
		for _, rc := range c.(discordgo.ActionsRow).Components {
			if rc.(discordgo.Button).CustomID == "cmd:watches" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("status should offer a My watches button")
	}
	b.HandleInteraction(press("cmd:watches", nil))
	r := api.last(t)
	if r.Data.Flags&discordgo.MessageFlagsEphemeral == 0 || !strings.Contains(r.Data.Embeds[0].Title, "Your watches") {
		t.Errorf("a command button should reply privately with that command: %+v", r.Data.Embeds[0])
	}
}

func TestInboxAndWatchCommands(t *testing.T) {
	b, api, st := newBot(t)
	b.HandleInteraction(command("inbox", "dm-5", "", 0))
	if !strings.Contains(api.text(t), "isn't linked") {
		t.Fatalf("unlinked inbox: %q", api.text(t))
	}
	st.Link("dc:dm-5", "g1alice")
	st.AddRecent("g1alice", state.Recent{Key: "k", Kind: "watch", Title: "Challenge created", Context: "tengen/v3 · you're the opponent", Time: time.Now()})
	b.HandleInteraction(command("inbox", "dm-5", "", 0))
	if c := api.text(t); !strings.Contains(c, "Your inbox") || !strings.Contains(c, "Challenge created: tengen/v3 · you're the opponent · just now") {
		t.Errorf("inbox = %q", c)
	}
	b.HandleInteraction(command("watch", "dm-5", "", 0))
	if c := api.text(t); !strings.Contains(c, "Watch an app") || !strings.Contains(c, "Hearth positions") {
		t.Errorf("watch = %q", c)
	}
	names := map[string]bool{}
	for _, o := range Command.Options {
		names[o.Name] = true
	}
	for _, want := range []string{"link", "inbox", "watch", "status", "watches", "unmute", "stop", "help"} {
		if !names[want] {
			t.Errorf("/bellcote is missing %q", want)
		}
	}
}

// termCode finds the link code in a "Use the terminal" button.
func termCode(rows []discordgo.MessageComponent) []string {
	re := regexp.MustCompile(`^cmd:term:([0-9a-f]{32})$`)
	for _, r := range rows {
		row, ok := r.(discordgo.ActionsRow)
		if !ok {
			continue
		}
		for _, c := range row.Components {
			if btn, ok := c.(discordgo.Button); ok {
				if m := re.FindStringSubmatch(btn.CustomID); m != nil {
					return m
				}
			}
		}
	}
	return nil
}
