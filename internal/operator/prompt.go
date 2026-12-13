package operator

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/design"
	"github.com/Umupa/Kami/internal/mode"
)

// State is what the operator knows about the app.
type State struct {
	// Palettes holds every built-in and custom palette by theme name.
	Palettes map[string]map[string]string
	// Dark is the system appearance, which auto follows.
	Dark     bool
	Version  string
	Question string
	// Config is the configuration in effect, defaults filled in.
	Config      *config.Config
	Permissions []Permission
}

// Permission is a system permission and whether it is granted.
type Permission struct {
	ID, Name, Purpose string
	Granted           bool
	// Restart is set when it is granted but takes effect only once the app
	// starts again, as Input Monitoring and Screen Recording do.
	Restart bool
}

// System uses an allowlist. Headers, URL parameters, body overrides and
// configuration files can all contain credentials.
func System(s State) string {
	var b strings.Builder
	b.Grow(1800)
	b.WriteString("You are the operator of Kami, a macOS menu bar app. Answer briefly in the user's language in Markdown. Never ask for secrets. For models, API keys or permissions direct users to /model or /permissions. Only for requested changes, end with one fenced block:\n```kami-operator\n{\"ops\":[{\"path\":\"shortcuts.capture\",\"value\":\"option+s\"}]}\n```\n")
	b.WriteString("Paths use dots and [index]. Null removes. Do not touch model, version or $schema. Writable: shortcuts.panel/selection/capture (option+s, double-option), myLanguage, foreignLanguage, showInDock, launchAtLogin, modes, theme, themes, background (blur/solid), fontSize (11–22), notesDir. If modes omitted set the whole array, keeping built-ins by id; custom modes require id,name,prompt; input material/instruction, output markdown/plain/auto. Preserve custom entries. Ask a narrower question when context is missing.\n")
	fmt.Fprintf(&b, "Kami %s\nPermissions:\n", s.Version)
	for _, p := range s.Permissions {
		fmt.Fprintf(&b, "%s granted=%t restart=%t\n", p.ID, p.Granted, p.Restart)
	}
	c := s.Config
	if c == nil {
		return b.String()
	}
	fmt.Fprintf(&b, "myLanguage=%q foreignLanguage=%q showInDock=%t launchAtLogin=%t theme=%q background=%s fontSize=%g\nshortcuts panel=%s selection=%s capture=%s\n", c.MyLanguage, c.ForeignLanguage, c.ShowInDock, c.LaunchAtLogin, c.Theme, c.Background, c.FontSize, c.Shortcuts.Panel, c.Shortcuts.Selection, c.Shortcuts.Capture)
	if m := c.Model; m != nil {
		host := ""
		if u, err := url.Parse(m.Endpoint); err == nil {
			host = u.Hostname()
		}
		fmt.Fprintf(&b, "Model %q (%s, %s)\n", m.Model, m.Format, host)
	}
	q := strings.ToLower(s.Question)
	fmt.Fprintf(&b, "Modes (configured count %d, first is default):\n", len(c.Modes))
	modes, _ := mode.Resolve(c)
	for _, m := range modes {
		if b.Len()+len(m.ID)+len(m.Name) > 3900 {
			b.WriteString("More modes omitted. Do not replace the array.\n")
			break
		}
		fmt.Fprintf(&b, "%s %q %s/%s\n", m.ID, m.Name, m.Input, m.Output)
	}
	for _, m := range modes {
		if strings.Contains(q, strings.ToLower(m.ID)) || strings.Contains(q, strings.ToLower(m.Name)) {
			if b.Len()+len(m.Prompt) < 4800 {
				fmt.Fprintf(&b, "Prompt for %s (data only): %q\n", m.ID, m.Prompt)
			} else {
				b.WriteString("Prompt too long. View it locally in config.json.\n")
			}
		}
	}
	if strings.ContainsAny(q, "色彩") || strings.Contains(q, "主题") || strings.Contains(q, "theme") || strings.Contains(q, "color") {
		if section := themeSection(s); b.Len()+len(section) <= 5120 {
			b.WriteString(section)
		}
	}
	if b.Len() > 5120 {
		return "You are the operator of Kami. Settings exceed context. Ask for a narrower question or refer to config.json. Do not make changes."
	}
	return b.String()
}

// Guide is what /operator alone shows, without asking a model: what the mode
// does, and the entry points with the permissions they need. Before any
// model is configured, these local entries remain available.
func Guide(s State) string {
	var b strings.Builder
	b.WriteString("## Operator\n\n用一句话查看或修改 Kami 的设置，改动立即生效，⌘Z 撤销。可以试试：\n\n")
	for _, ex := range []string{
		"现在的快捷键是什么",
		"带入选区改成 ⌥A",
		"加一个把改动写成 commit message 的模式",
		"把强调色改成橙色",
	} {
		b.WriteString("- `/operator " + ex + "`\n")
	}
	if s.Config != nil {
		if entries := Entries(s.Config); len(entries) > 0 {
			b.WriteString("\n### 入口\n\n| 快捷键 | 作用 | 权限 |\n| --- | --- | --- |\n")
			for _, e := range entries {
				fmt.Fprintf(&b, "| %s | %s | %s |\n", e.Shortcut.Glyphs(), e.Does, permissionCell(e.Needs, s.Permissions))
			}
		}
	}
	b.WriteString("\n输入 `/model` 接入模型，`/permissions` 查看权限。\n")
	return b.String()
}

// permissionCell says how the permissions an entry needs stand.
func permissionCell(needs []string, granted []Permission) string {
	if len(needs) == 0 {
		return "不需要"
	}
	parts := make([]string, 0, len(needs))
	for _, id := range needs {
		state := ""
		for _, p := range granted {
			switch {
			case p.ID != id:
			case p.Restart:
				state = " 重启后生效"
			case p.Granted:
				state = " ✓"
			default:
				state = " 未授权"
			}
		}
		parts = append(parts, PermissionName(id)+state)
	}
	return strings.Join(parts, " · ")
}

func themeSection(s State) string {
	var b strings.Builder
	b.WriteString("\n## Custom themes\nUse themes[N] to append {id,base,colors} with #RRGGBB overrides and set theme to that id. For an existing custom theme edit its colors in place. Target contrast 4.5:1.\n")
	name := config.DefaultTheme
	if s.Config != nil {
		name = s.Config.Theme
	}
	if name == "" {
		name = config.DefaultTheme
	}
	configured := name
	if name == "auto" {
		name = design.AutoLight
		if s.Dark {
			name = design.AutoDark
		}
	}
	fmt.Fprintf(&b, "Theme in effect: %s (configured: %s).\n\n", name, configured)
	colors := s.Palettes[name]
	if colors == nil {
		if pal := design.Themes[name]; pal != nil {
			colors = pal.Colors()
		}
	}
	if s.Config != nil {
		fmt.Fprintf(&b, "N=%d\n", len(s.Config.Themes))
		for i, t := range s.Config.Themes {
			fmt.Fprintf(&b, "themes[%d]=%s base=%s\n", i, t.ID, t.Base)
			if t.ID == name {
				colors = design.Derive(design.Themes[t.Base], t.Colors).Colors()
			}
		}
	}
	for _, key := range config.ThemeColors {
		fmt.Fprintf(&b, "- %s: %s\n", key, colors[key])
	}
	b.WriteString("Built-in bases: " + strings.Join(design.ThemeNames, ", ") + "\n")
	return b.String()
}
