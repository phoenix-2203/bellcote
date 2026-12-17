// Package alert is Bellcote's message format. The engine and the bots build
// a Message once; each chat app renders it natively (Telegram HTML with
// inline buttons, Discord embeds with buttons), and Plain renders it for
// logs and tests.
package alert

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

// Tone sets the accent of a message: its icon and, on Discord, its colour.
type Tone int

const (
	// Action means something on chain needs the reader.
	Action Tone = iota
	// Success confirms something the reader did.
	Success
	// Warning reports something the reader should know went away.
	Warning
	// Info answers a command.
	Info
)

// Icon is the tone's single leading symbol.
func (t Tone) Icon() string {
	switch t {
	case Success:
		return "✅"
	case Warning:
		return "⚠️"
	case Info:
		return "🔗"
	}
	return "🔔"
}

// Color is the tone's Discord embed colour. Action uses the brass of a bell.
func (t Tone) Color() int {
	switch t {
	case Success:
		return 0x3BA55D
	case Warning:
		return 0xED4245
	case Info:
		return 0x5865F2
	}
	return 0xD4A94A
}

// Field is one labelled value.
type Field struct {
	Name  string
	Value string
	Code  bool // show the value in monospace, e.g. an address
}

// Button opens a URL.
type Button struct {
	Label string
	URL   string
}

// CommandButton runs one of the bot's commands. Command is the
// platform-neutral name: link, status, watches, unmute, stop or help.
type CommandButton struct {
	Label   string
	Command string
}

// Message is one alert or bot reply.
type Message struct {
	Tone    Tone
	Icon    string // overrides Tone.Icon when set
	Title   string
	Context string // one line under the title
	Body    string
	Fields  []Field
	Code    string // a block of monospace text, such as a command to copy
	Buttons []Button
	Actions []CommandButton
	Footer  string

	// MuteKey, when set, adds a button that silences this source in this
	// chat for a time the reader picks. MuteName is how the source is shown.
	MuteKey  string
	MuteName string
}

// IconText is the leading symbol.
func (m Message) IconText() string {
	if m.Icon != "" {
		return m.Icon
	}
	return m.Tone.Icon()
}

// Plain renders the message as plain text.
func (m Message) Plain() string {
	var b strings.Builder
	b.WriteString(m.IconText() + " " + m.Title + "\n")
	if m.Context != "" {
		b.WriteString(m.Context + "\n")
	}
	if m.Body != "" {
		b.WriteString("\n" + m.Body + "\n")
	}
	if len(m.Fields) > 0 {
		b.WriteString("\n")
		for _, f := range m.Fields {
			b.WriteString(f.Name + ": " + f.Value + "\n")
		}
	}
	if m.Code != "" {
		b.WriteString("\n" + m.Code + "\n")
	}
	for _, btn := range m.Buttons {
		b.WriteString("\n" + btn.Label + ": " + btn.URL)
	}
	if len(m.Buttons) > 0 {
		b.WriteString("\n")
	}
	if m.Footer != "" {
		b.WriteString("\n" + m.Footer + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// KeyFor returns a short, stable key for a source package path. It fits
// in a Telegram callback (64 bytes) and a Discord custom ID (100).
func KeyFor(pkgPath string) string {
	sum := sha256.Sum256([]byte(pkgPath))
	return hex.EncodeToString(sum[:6])
}

// ShortAddr shortens a Gno address to its start and end: g1vnnne…a2cp5.
func ShortAddr(a string) string {
	if IsAddress(a) && len(a) > 16 {
		return a[:7] + "…" + a[len(a)-5:]
	}
	return a
}

// IsAddress reports whether s looks like a Gno bech32 address.
func IsAddress(s string) bool {
	if len(s) != 40 || !strings.HasPrefix(s, "g1") {
		return false
	}
	for _, r := range s[2:] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z') {
			return false
		}
	}
	return true
}

// ShortPkg names a realm briefly. For gno.land/r/<address>/tengen/v3 it
// returns "tengen/v3"; for gno.land/r/demo/boards it returns "demo/boards".
func ShortPkg(p string) string {
	p = strings.TrimPrefix(p, "gno.land/")
	p = strings.TrimPrefix(p, "r/")
	p = strings.TrimPrefix(p, "p/")
	parts := strings.Split(p, "/")
	if len(parts) > 1 && IsAddress(parts[0]) {
		parts = parts[1:]
	}
	return strings.Join(parts, "/")
}

// Thousands64 groups the digits of a decimal string, leaving anything that
// isn't a plain number as it is.
func Thousands64(v string) string {
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return Clean(v, 40)
	}
	return Thousands(n)
}

// Amount writes a token amount given in base units with its decimals:
// Amount("102000000", 6) is "102" and Amount("1234500", 6) is "1.2345".
// Digits are grouped by thousands and trailing zeros dropped. Anything that
// isn't a whole number is returned cleaned, as it came.
func Amount(v string, decimals int) string {
	neg := strings.HasPrefix(v, "-")
	digits := strings.TrimPrefix(v, "-")
	if digits == "" || decimals < 0 || strings.TrimLeft(digits, "0123456789") != "" {
		return Clean(v, 40)
	}
	for len(digits) <= decimals {
		digits = "0" + digits
	}
	whole, frac := digits[:len(digits)-decimals], strings.TrimRight(digits[len(digits)-decimals:], "0")
	whole = strings.TrimLeft(whole, "0")
	if whole == "" {
		whole = "0"
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if frac != "" {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	return b.String()
}

// AppName is how an alert names an app: its short path without a trailing
// version, so "gno.land/r/g1…/tengen/v3" reads "tengen".
func AppName(p string) string {
	s := ShortPkg(p)
	if i := strings.LastIndex(s, "/v"); i > 0 {
		if _, err := strconv.Atoi(s[i+2:]); err == nil {
			s = s[:i]
		}
	}
	// A user namespace ("nym-coogift777/coo", "nym-finney001/day100") names
	// the deployer, not the app: people know it as "coo".
	if i := strings.LastIndexByte(s, '/'); i > 0 && strings.HasPrefix(s, "nym-") {
		s = s[i+1:]
	}
	return s
}

// Title capitalises an app's name for a heading: "coo" becomes "Coo".
func Title(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Sentence capitalises the first letter and ends with a full stop.
func Sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// Humanize turns an event name into words: "ChallengeCreated" becomes
// "Challenge created", "milestone_approved" becomes "Milestone approved".
func Humanize(s string) string {
	var words []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			words = append(words, string(cur))
			cur = cur[:0]
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case r == '_' || r == '-' || r == ' ':
			flush()
		case unicode.IsUpper(r) && i > 0 && (unicode.IsLower(rs[i-1]) ||
			i+1 < len(rs) && unicode.IsLower(rs[i+1]) && (unicode.IsUpper(rs[i-1]) || unicode.IsDigit(rs[i-1]))):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	for i, w := range words {
		if isAcronym(w) {
			continue
		}
		w = strings.ToLower(w)
		if upper[w] {
			words[i] = strings.ToUpper(w)
			continue
		}
		if i == 0 {
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			w = string(r)
		}
		words[i] = w
	}
	return strings.Join(words, " ")
}

// upper lists short words that read as acronyms even when written in
// lower case, as event fields often are.
var upper = map[string]bool{"id": true, "url": true, "nft": true, "dao": true, "pnl": true}

func isAcronym(w string) bool {
	if len([]rune(w)) < 2 {
		return false
	}
	for _, r := range w {
		if !unicode.IsUpper(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// Thousands formats n with commas: 1739909 becomes "1,739,909".
func Thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// Clean strips control characters and caps length, so content from a
// realm cannot break a message's layout.
func Clean(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}

// Network names a chain ID for people: "onyx-1" becomes "Onyx".
func Network(chainID string) string {
	name := chainID
	if i := strings.LastIndex(name, "-"); i > 0 {
		if _, err := strconv.Atoi(name[i+1:]); err == nil {
			name = name[:i]
		}
	}
	if name == "" || name == "gnoland" {
		return "Gno.land"
	}
	r := []rune(name)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// signActions maps the signing page's actions to the realm function and
// argument names gnoweb's call form uses, for when no page is configured.
var signActions = map[string]struct {
	fn   string
	args map[string]string
}{
	"link":   {"LinkChannel", nil}, // the hash needs the signer's address, so it can't be filled in
	"watch":  {"AddWatch", map[string]string{"pkg": "pkgPath", "event": "eventType", "attr": "attrKey"}},
	"allow":  {"Allow", map[string]string{"realm": "sender"}},
	"revoke": {"Revoke", map[string]string{"realm": "sender"}},
	"ack":    {"Ack", map[string]string{"id": "id"}},
	"remove": {"RemoveWatch", map[string]string{"id": "id"}},
	"unlink": {"Unlink", nil},
}

// SignLink links to one Bellcote call, ready to sign. With a signing page
// (signURL) it opens that page, where a browser wallet signs in one
// approval; otherwise it opens gnoweb's call form on realmURL. kv holds the
// page's field names and values, in pairs.
func SignLink(signURL, realmURL, action string, kv ...string) string {
	if signURL != "" {
		q := url.Values{"action": {action}}
		secret := url.Values{}
		for i := 0; i+1 < len(kv); i += 2 {
			if kv[i] == "code" {
				// After "#", a secret never reaches a server or its logs.
				secret.Add(kv[i], kv[i+1])
				continue
			}
			q.Add(kv[i], kv[i+1])
		}
		sep := "?"
		if strings.Contains(signURL, "?") {
			sep = "&" // the page's own settings, such as net=, come first
		}
		link := signURL + sep + q.Encode()
		if len(secret) > 0 {
			link += "#" + secret.Encode()
		}
		return link
	}
	a := signActions[action]
	u := realmURL + "$help&func=" + a.fn
	for i := 0; i+1 < len(kv); i += 2 {
		if name, ok := a.args[kv[i]]; ok {
			u += "&" + name + "=" + url.QueryEscape(kv[i+1])
		}
	}
	return u
}

// Role says how an event concerns the reader, given the field that holds
// their address: "to" and "recipient" read as "sent to you", anything else
// as "you're the <field>".
func Role(attrKey string) string {
	switch strings.ToLower(attrKey) {
	case "to", "recipient", "receiver", "payee", "beneficiary", "for":
		return "sent to you"
	}
	return "you're the " + strings.ToLower(Humanize(attrKey))
}

// IsRealmPath reports whether s is a realm or package path.
func IsRealmPath(s string) bool {
	return strings.HasPrefix(s, "gno.land/r/") || strings.HasPrefix(s, "gno.land/p/")
}
