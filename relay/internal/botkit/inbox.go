package botkit

import (
	"strconv"
	"strings"
	"time"

	"bellcote/relay/internal/alert"
	"bellcote/relay/internal/state"
)

// maxInbox is how many recent alerts the inbox command shows.
const maxInbox = 8

// Inbox shows an address's most recent alerts in chat, so reading never
// needs a browser. Unread notices can all be marked read in one approval.
func Inbox(cfg Config, st *state.Store, addr string, now time.Time) alert.Message {
	recent := st.RecentOf(addr)
	m := alert.Message{
		Tone:    alert.Info,
		Icon:    "📬",
		Title:   "Your inbox",
		Context: alert.ShortAddr(addr),
		Actions: Menu(true),
	}
	if len(recent) == 0 {
		m.Body = "Nothing yet. Alerts from apps you watch and notices from apps you allow will collect here."
		m.Buttons = []alert.Button{{Label: "Open full inbox", URL: cfg.RealmURL + ":u/" + addr}}
		return m
	}
	var unread []string
	for i, r := range recent {
		if r.Kind == "notice" && !r.Read {
			unread = append(unread, strconv.FormatUint(r.NoticeID, 10))
		}
		if i >= maxInbox {
			continue
		}
		name := r.Title
		switch {
		case r.Kind == "notice" && !r.Read:
			name = "● " + name
		case r.Kind == "notice":
			name = "✓ " + name
		}
		value := r.Context
		if value == "" {
			value = alert.ShortPkg(r.Source)
		}
		value += " · " + ago(now.Sub(r.Time))
		m.Fields = append(m.Fields, alert.Field{Name: name, Value: value})
	}
	if len(unread) > 0 {
		m.Context += " · " + strconv.Itoa(len(unread)) + " unread"
	}
	switch {
	case len(unread) == 1:
		m.Buttons = append(m.Buttons, alert.Button{Label: "✍️ Mark as read", URL: cfg.sign("ack", "id", unread[0])})
	case len(unread) > 1 && cfg.SignURL != "":
		// One approval acknowledges them all; gnoweb's form can't bundle.
		m.Buttons = append(m.Buttons, alert.Button{
			Label: "✍️ Mark all " + strconv.Itoa(len(unread)) + " read",
			URL:   cfg.sign("ack", "ids", strings.Join(unread, ",")),
		})
	}
	m.Buttons = append(m.Buttons, alert.Button{Label: "Open full inbox", URL: cfg.RealmURL + ":u/" + addr})
	return m
}

// ago says how long ago something happened, briefly.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " min ago"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d.Hours())) + " h ago"
	}
	return strconv.Itoa(int(d.Hours()/24)) + " d ago"
}
