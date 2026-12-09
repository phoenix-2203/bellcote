package botkit

import (
	"strings"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/state"
)

// MuteChoice is one length of time the mute button offers.
type MuteChoice struct {
	Code  string // in button data
	Label string // on the button
	Long  string // in sentences
	D     time.Duration
}

// MuteChoices are offered when someone presses Mute.
var MuteChoices = []MuteChoice{
	{"1h", "1 hour", "1 hour", time.Hour},
	{"8h", "8 hours", "8 hours", 8 * time.Hour},
	{"1d", "1 day", "1 day", 24 * time.Hour},
	{"1w", "1 week", "1 week", 7 * 24 * time.Hour},
}

// Control is a button that sends data back to the bot.
type Control struct {
	Label string
	Data  string
}

// Button data for the mute flow. Every value carries the source key, so
// the bots can find and replace a source's buttons without other state.
//
//	mute:<key>          ask how long
//	mf:<key>:<code>     mute for that long
//	mc:<key>            cancel the question
//	unmute:<key>        lift the mute
func MuteData(key string) string { return "mute:" + key }

// MuteButton is the button an alert starts with.
func MuteButton(name, key string) Control {
	return Control{Label: "🔕 Mute " + name, Data: MuteData(key)}
}

// OwnsData reports whether button data belongs to the mute flow of key.
func OwnsData(data, key string) bool {
	return data == "mute:"+key || data == "unmute:"+key || data == "mc:"+key || strings.HasPrefix(data, "mf:"+key+":")
}

// KeyOf returns the source key in mute-flow button data.
func KeyOf(data string) (string, bool) {
	action, rest, ok := strings.Cut(data, ":")
	if !ok || rest == "" {
		return "", false
	}
	switch action {
	case "mute", "unmute", "mc":
		return rest, true
	case "mf":
		key, _, ok := strings.Cut(rest, ":")
		return key, ok && key != ""
	}
	return "", false
}

// HandleMute applies a press in the mute flow. It returns the rows of
// buttons that replace the source's current ones, and a short note for the
// person who pressed. ok is false for data that isn't part of the flow.
func HandleMute(st *state.Store, target, data string, now time.Time) (rows [][]Control, note string, ok bool) {
	key, ok := KeyOf(data)
	if !ok {
		return nil, "", false
	}
	name := key
	if p, found := st.SourceOf(key); found {
		name = alert.ShortPkg(p)
	}
	action, rest, _ := strings.Cut(data, ":")
	switch action {
	case "mute":
		var choices []Control
		for _, c := range MuteChoices {
			choices = append(choices, Control{Label: c.Label, Data: "mf:" + key + ":" + c.Code})
		}
		return [][]Control{choices, {{Label: "Cancel", Data: "mc:" + key}}}, "Mute " + name + " for how long?", true
	case "mf":
		_, code, _ := strings.Cut(rest, ":")
		for _, c := range MuteChoices {
			if c.Code == code {
				st.MuteSource(target, key, now.Add(c.D))
				return [][]Control{{{Label: "🔔 Unmute " + name + " · muted " + c.Long, Data: "unmute:" + key}}},
					"Muted " + name + " in this chat for " + c.Long + ".", true
			}
		}
		return nil, "", false
	case "mc":
		return [][]Control{{MuteButton(name, key)}}, "", true
	case "unmute":
		st.UnmuteSource(target, key)
		return [][]Control{{MuteButton(name, key)}}, name + " can reach this chat again.", true
	}
	return nil, "", false
}
