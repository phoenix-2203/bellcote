package telegram

import (
	"strings"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/botkit"
)

// maxText is Telegram's message limit, with room to spare.
const maxText = 4000

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func esc(s string) string { return escaper.Replace(s) }

// Render turns a message into Telegram HTML and an inline keyboard:
//
//	🔔 Challenge created
//	tengen/v3 · you're the opponent
//
//	Game ID  23
//	Creator  g1xh3nh…8d6al
//
//	Onyx · block 1,739,909 · watch #4
//	[Open tengen/v3] [Inbox]
//	[🔕 Mute tengen/v3]
func Render(m alert.Message) (string, *Keyboard) {
	html := renderText(m, true)
	if len([]rune(html)) > maxText {
		html = renderText(m, false) // drop the code block first
	}
	if r := []rune(html); len(r) > maxText {
		html = string(r[:maxText-1]) + "…"
	}
	return html, keyboard(m)
}

func renderText(m alert.Message, withCode bool) string {
	var b strings.Builder
	b.WriteString(esc(m.IconText()) + " <b>" + esc(m.Title) + "</b>\n")
	if m.Context != "" {
		b.WriteString("<i>" + esc(m.Context) + "</i>\n")
	}
	if m.Body != "" {
		b.WriteString("\n" + esc(m.Body) + "\n")
	}
	if len(m.Fields) > 0 {
		b.WriteString("\n")
		for _, f := range m.Fields {
			v := esc(f.Value)
			if f.Code {
				v = "<code>" + v + "</code>"
			}
			b.WriteString("<b>" + esc(f.Name) + "</b>  " + v + "\n")
		}
	}
	if withCode && m.Code != "" {
		b.WriteString("\n<pre><code>" + esc(m.Code) + "</code></pre>\n")
	}
	if m.Footer != "" {
		b.WriteString("\n<i>" + esc(m.Footer) + "</i>\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// keyboard lays out buttons two to a row, with the mute toggle last.
func keyboard(m alert.Message) *Keyboard {
	kb := &Keyboard{}
	var row []KeyButton
	for _, btn := range m.Buttons {
		row = append(row, KeyButton{Text: btn.Label, URL: btn.URL})
		if len(row) == 2 {
			kb.Rows = append(kb.Rows, row)
			row = nil
		}
	}
	if len(row) > 0 && len(m.Actions) > 0 {
		kb.Rows = append(kb.Rows, row)
		row = nil
	}
	for _, a := range m.Actions {
		row = append(row, KeyButton{Text: a.Label, CallbackData: "cmd:" + a.Command})
		if len(row) == 2 {
			kb.Rows = append(kb.Rows, row)
			row = nil
		}
	}
	if m.MuteKey != "" {
		c := botkit.MuteButton(m.MuteName, m.MuteKey)
		row = append(row, KeyButton{Text: c.Label, CallbackData: c.Data})
	}
	if len(row) > 0 {
		kb.Rows = append(kb.Rows, row)
	}
	if len(kb.Rows) == 0 {
		return nil
	}
	return kb
}
