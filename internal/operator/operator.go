// Package operator is the panel's operator mode: a source that starts with
// /operator asks about the app's own settings or changes them, in natural
// language, answered by the configured model.
package operator

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Umupa/Kami/internal/config"
)

// Command is what starts operator mode at the start of a source.
const Command = "/operator"

// Token recognizes only a complete ASCII command with a word boundary.
// Leading whitespace is ASCII too, so its byte and rune offsets agree.
func Token(text string) (start, end int, ok bool) {
	const ws = " \t\r\n\f"
	rest := strings.TrimLeft(text, ws)
	if !strings.HasPrefix(rest, Command) || len(rest) > len(Command) && !strings.ContainsRune(ws, rune(rest[len(Command)])) {
		return 0, 0, false
	}
	start = len(text) - len(rest)
	return start, start + len(Command), true
}

func Leading(text string) (string, bool) {
	_, end, ok := Token(text)
	if !ok {
		return text, false
	}
	return strings.TrimSpace(text[end:]), true
}

// fence opens the block at the end of a reply that carries what to change.
const fence = "```kami-operator"

// Plan is what a reply asks the app to do.
type Plan struct {
	Ops     []config.Op `json:"ops"`
	Actions []string    `json:"actions"`
}

// Actions the model may ask for.
const (
	ActionCopyAgentPrompt = "copy-agent-prompt"
	ActionOpenPermission  = "open-permission:" // + accessibility, input-monitoring, screen-recording
)

// Visible returns the part of a reply to show: without the plan block, and,
// while the reply streams, without a line that may be the block's start.
func Visible(reply string) string {
	if i := strings.Index(reply, fence); i >= 0 {
		return strings.TrimRight(reply[:i], " \t\n")
	}
	last := reply[strings.LastIndex(reply, "\n")+1:]
	if last != "" && strings.HasPrefix(fence, last) && strings.HasPrefix(last, "`") {
		return strings.TrimRight(reply[:len(reply)-len(last)], " \t\n")
	}
	return reply
}

// ParsePlan reads the plan block of a finished reply; ok is false when it
// has none.
func ParsePlan(reply string) (p Plan, ok bool, err error) {
	i := strings.Index(reply, fence)
	if i < 0 {
		return Plan{}, false, nil
	}
	body := reply[i+len(fence):]
	if j := strings.Index(body, "```"); j >= 0 {
		if strings.TrimSpace(body[j+3:]) != "" {
			return Plan{}, true, errors.New("operator: trailing content")
		}
		body = body[:j]
	} else {
		return Plan{}, true, errors.New("operator: incomplete plan")
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(body)), &p); err != nil {
		return Plan{}, true, fmt.Errorf("operator: unreadable plan: %w", err)
	}
	return p, true, nil
}

// ErrNoModel is an operator request without a model to answer it.
var ErrNoModel = errors.New("operator: no model configured")

// ChangesText says what an edit changed, for the end of the reply.
func ChangesText(changes []config.Change) string {
	if len(changes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n---\n\n已修改（⌘Z 撤销）：\n\n")
	for _, c := range changes {
		before, after := shown(c.Before), shown(c.After)
		if strings.HasPrefix(c.Path, "shortcuts.") {
			before, after = shortcut(c.Before), shortcut(c.After)
		}
		fmt.Fprintf(&b, "- `%s`：%s → %s\n", c.Path, before, after)
	}
	return b.String()
}

// shortcut shows a shortcut value as its glyphs, as ⌃⌥S.
func shortcut(v string) string {
	var s string
	if json.Unmarshal([]byte(v), &s) != nil || s == "" {
		return shown(v)
	}
	sc, err := config.ParseShortcut(s)
	if err != nil {
		return shown(v)
	}
	return sc.Glyphs()
}

func shown(v string) string {
	if v == "" {
		return "（无）"
	}
	const max = 80
	if utf8.RuneCountInString(v) > max {
		v = string([]rune(v)[:max]) + "…"
	}
	return "`" + strings.ReplaceAll(v, "`", "'") + "`"
}
