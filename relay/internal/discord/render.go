package discord

import (
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/botkit"
)

// Discord's limits for embeds and buttons.
const (
	maxURL         = 512 // Discord's limit for a link button's URL
	maxTitle       = 256
	maxDescription = 4096
	maxFieldName   = 256
	maxFieldValue  = 1024
	maxFooter      = 2048
	maxLabel       = 80
	maxFields      = 25
	maxPerRow      = 5
)

// Render turns a message into a Discord embed and button rows. The embed's
// colour follows the message's tone; fields sit three to a line.
func Render(m alert.Message, now time.Time) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	e := &discordgo.MessageEmbed{
		Title:     cut(m.IconText()+"  "+m.Title, maxTitle),
		Color:     m.Tone.Color(),
		Timestamp: now.UTC().Format(time.RFC3339),
	}
	var desc []string
	if m.Context != "" {
		desc = append(desc, "*"+escape(m.Context)+"*")
	}
	if m.Body != "" {
		desc = append(desc, escape(m.Body))
	}
	if m.Code != "" {
		desc = append(desc, "```sh\n"+strings.ReplaceAll(m.Code, "```", "'''")+"\n```")
	}
	e.Description = cut(strings.Join(desc, "\n\n"), maxDescription)
	for i, f := range m.Fields {
		if i == maxFields {
			break
		}
		v := escape(f.Value)
		if f.Code {
			v = "`" + strings.ReplaceAll(f.Value, "`", "'") + "`"
		}
		e.Fields = append(e.Fields, &discordgo.MessageEmbedField{
			Name: cut(f.Name, maxFieldName), Value: cut(v, maxFieldValue), Inline: len(f.Value) <= 40,
		})
	}
	footer := "Bellcote"
	if m.Footer != "" {
		footer += " · " + m.Footer
	}
	e.Footer = &discordgo.MessageEmbedFooter{Text: cut(footer, maxFooter)}

	var buttons []discordgo.MessageComponent
	for _, btn := range m.Buttons {
		if len(btn.URL) > maxURL {
			continue // Discord rejects the whole message for one long link
		}
		buttons = append(buttons, discordgo.Button{Style: discordgo.LinkButton, Label: cut(btn.Label, maxLabel), URL: btn.URL})
	}
	for _, a := range m.Actions {
		buttons = append(buttons, discordgo.Button{Style: discordgo.SecondaryButton, Label: cut(a.Label, maxLabel), CustomID: "cmd:" + a.Command})
	}
	if m.MuteKey != "" {
		c := botkit.MuteButton(m.MuteName, m.MuteKey)
		buttons = append(buttons, discordgo.Button{Style: discordgo.SecondaryButton, Label: cut(c.Label, maxLabel), CustomID: c.Data})
	}
	var rows []discordgo.MessageComponent
	for len(buttons) > 0 {
		n := min(len(buttons), maxPerRow)
		rows = append(rows, discordgo.ActionsRow{Components: buttons[:n]})
		buttons = buttons[n:]
	}
	return e, rows
}

// escape stops realm-supplied text from being read as Discord markdown.
var mdEscaper = strings.NewReplacer(`\`, `\\`, "*", `\*`, "_", `\_`, "~", `\~`, "`", "\\`", "|", `\|`, ">", `\>`, "@", "@​")

func escape(s string) string { return mdEscaper.Replace(s) }

func cut(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
