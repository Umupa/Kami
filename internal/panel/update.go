package panel

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/Umupa/Kami/internal/design"
)

// A newer version of Kami takes the panel over as it opens
// (requirements F14): its version, a choice on the control bar, and its
// notes. The user's own session stays underneath and comes back with any
// choice but a restart. A check the user asks for shows on the same screen
// until it finds a newer version or says there is none.

// UpdatePhase is where a newer version is.
type UpdatePhase int

const (
	UpdateAvailable UpdatePhase = iota + 1
	UpdateDownloading
	// UpdateReady: installed, in effect once Kami restarts.
	UpdateReady
	UpdateFailed
	// The phases of a check the user asked for, before it found a newer
	// version. UpdateUnsupported: a build that does not update, as `mygo dev`.
	UpdateChecking
	UpdateLatest
	UpdateCheckFailed
	UpdateUnsupported
	UpdateReadOnly
)

// checked reports whether s is the outcome of a check rather than a newer
// version: no notes, nothing to install.
func (s UpdateState) checked() bool { return s.Phase >= UpdateChecking }

// UpdateState is a newer version as the panel shows it.
type UpdateState struct {
	Phase            UpdatePhase
	Current, Version string
	// Notes are the version's release notes in Markdown.
	Notes string
	// Progress is the share downloaded, 0 to 1; below 0 when the size is
	// not known yet.
	Progress float64
}

// Updates is what the panel does about a newer version. Main thread.
type Updates struct {
	// Offer returns the update to show as the panel opens; false when there
	// is none, or the user put it off or skipped it.
	Offer func() (UpdateState, bool)
	// State returns the update as it is now, for the screen showing it.
	State func() (UpdateState, bool)
	// Install downloads the update and puts it in place; it does not
	// restart. Later puts the update off for this run; Skip for good.
	Install, Later, Skip func()
	Restart              func()
	// Check looks for a newer version now, as /update and the menu do.
	Check func()
	// Version is the running version.
	Version string
}

// updateChoice is an item of the update screen's control bar.
type updateChoice struct {
	label string
	do    func(p *Panel)
}

// ShowUpdate opens the update screen, as the menu bar's update item does,
// whether or not the user put it off.
func (p *Panel) ShowUpdate() {
	if p.deps.Updates.State == nil {
		return
	}
	if _, ok := p.deps.Updates.State(); ok {
		p.openUpdate()
	}
}

// offerUpdate opens the update screen as the panel shows, unless the user
// is setting Kami up.
func (p *Panel) offerUpdate() {
	if p.updating || p.deps.Updates.Offer == nil || p.unconfigured() || p.setup != nil {
		return
	}
	if _, ok := p.deps.Updates.Offer(); ok {
		p.openUpdate()
	}
}

func (p *Panel) openUpdate() {
	if !p.updating {
		p.leastBeforeUpdate = p.least
	}
	p.updating, p.updateIdx, p.focusUpdate = true, 1, true
	p.updatePhase = 0
}

// closeUpdate gives the panel back to the user's session.
func (p *Panel) closeUpdate() {
	p.updating, p.updateConfirmed = false, false
	p.least = p.leastBeforeUpdate
	if p.fixedHeight > 0 {
		// fit leaves a resized panel alone, so it goes back here.
		p.resizeTo(p.fixedHeight)
	}
	p.sourceIn.Focus()
}

// checkUpdate checks now and shows the outcome.
func (p *Panel) checkUpdate() {
	if p.deps.Updates.Check == nil {
		return
	}
	p.deps.Updates.Check()
	p.ShowUpdate()
}

// updateChoices are what the control bar offers in a phase. The first is
// the default; the second, or the only one, puts the update off or closes
// the screen.
func updateChoices(s UpdateState) []updateChoice {
	later := updateChoice{"稍后", func(p *Panel) {
		p.deps.Updates.Later()
		p.closeUpdate()
	}}
	closing := func(label string) updateChoice {
		return updateChoice{label, func(p *Panel) {
			p.deps.Updates.Later()
			p.closeUpdate()
		}}
	}
	skip := updateChoice{"跳过这个版本", func(p *Panel) {
		p.deps.Updates.Skip()
		p.closeUpdate()
	}}
	install := func(label string) updateChoice {
		return updateChoice{label, func(p *Panel) {
			// Confirmed once: the restart follows the download while the
			// panel stays up (updateView).
			p.updateConfirmed = !p.hasWork()
			p.deps.Updates.Install()
		}}
	}
	switch s.Phase {
	case UpdateDownloading:
		label := "下载中…"
		if s.Progress >= 0 {
			label = fmt.Sprintf("下载中 %d%%", int(s.Progress*100))
		}
		return []updateChoice{{label, func(*Panel) {}}, later}
	case UpdateReady:
		return []updateChoice{{"立即重启", func(p *Panel) { p.updateConfirmed = true }}, later}
	case UpdateFailed:
		return []updateChoice{install("重试"), later, skip}
	case UpdateChecking:
		return []updateChoice{{"检查中…", func(*Panel) {}}, closing("关闭")}
	case UpdateCheckFailed:
		return []updateChoice{{"重试", func(p *Panel) { p.checkUpdate() }}, closing("关闭")}
	case UpdateLatest, UpdateUnsupported, UpdateReadOnly:
		return []updateChoice{closing("好")}
	}
	return []updateChoice{install("安装并重启"), later, skip}
}

// updateTitle is the first line of the update screen, and its muted end.
func updateTitle(s UpdateState) (string, string) {
	switch s.Phase {
	case UpdateReady:
		return fmt.Sprintf("Kami %s 已安装", s.Version), " · 重启后生效"
	case UpdateFailed:
		return fmt.Sprintf("Kami %s 安装失败", s.Version), " · 当前 " + s.Current + "，可以重试"
	case UpdateChecking:
		return "正在检查更新", " · 当前 " + s.Current
	case UpdateLatest:
		return fmt.Sprintf("Kami %s 已是最新版本", s.Current), ""
	case UpdateCheckFailed:
		return "检查更新失败", " · 当前 " + s.Current + "，可以重试"
	case UpdateReadOnly:
		return "无法写入应用", " · 请移入「应用程序」后重新打开，或检查文件权限"
	case UpdateUnsupported:
		return fmt.Sprintf("Kami %s", s.Current), " · 开发版不检查更新"
	}
	return fmt.Sprintf("Kami %s 可以安装", s.Version), " · 当前 " + s.Current
}

var updateIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.8"/><path d="M8 5v5.2M5.7 8.2 8 10.5l2.3-2.3"/></svg>`))

// updateView is the panel while it shows a newer version.
func (p *Panel) updateView(c *ui.Context, pal *design.Palette) {
	s, ok := p.deps.Updates.State()
	if !ok {
		p.closeUpdate()
		c.Invalidate()
		return
	}
	choices := updateChoices(s)
	if p.updatePhase != s.Phase {
		p.updatePhase = s.Phase
		p.updateIdx = 1
		if s.Phase == UpdateCheckFailed {
			p.updateIdx = 0
		}
	}
	p.updateIdx = min(p.updateIdx, len(choices)-1)

	title, rest := updateTitle(s)
	if p.hasWork() && (s.Phase == UpdateAvailable || s.Phase == UpdateReady) {
		rest = " · 重启将清空临时对话与原文"
	}
	headIcon, headBg, headCol := updateIcon, pal.Chosen(), pal.Accent
	switch s.Phase {
	case UpdateReady, UpdateLatest:
		headIcon, headBg, headCol = checkCircleIcon, pal.SuccessFill(), pal.Success()
	case UpdateFailed, UpdateCheckFailed, UpdateReadOnly:
		headIcon, headBg, headCol = alertIcon, pal.DangerFill(), pal.DangerText()
	}
	ui.Row(c.Key("update-title")).Shrink(0).PaddingX(design.SpaceX).PaddingY(design.SpaceSourceY).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Size(24, 24).Radius(12).Background(headBg).Center().Shrink(0).Children(func() {
			ui.Icon(c, headIcon).Size(14, 14).TextColor(headCol)
		})
		ui.Row(c).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, title).FontSize(p.sz.Source).FontWeight(650).TextColor(pal.Bright)
			if rest != "" {
				ui.Text(c, rest).FontSize(p.sz.Label).TextColor(pal.Muted)
			}
		})
	})

	if s.Phase == UpdateDownloading && s.Progress >= 0 {
		pct := float32(max(0, min(1, s.Progress)))
		ui.Box(c).FillWidth().Padding(0, design.SpaceX, 10, design.SpaceX).Shrink(0).Children(func() {
			ui.Box(c).FillWidth().Height(4).Radius(2).Background(pal.Well()).Clip().Children(func() {
				ui.Box(c).Height(4).WidthPercent(pct * 100).Radius(2).Background(pal.Accent)
			})
		})
	}

	if s.checked() {
		// The filler keeps the bar at the bottom of a taller panel.
		p.filler(c)
	} else {
		ui.Divider(c).Background(pal.Border)
		// The notes take the room a filler would, so they never share it.
		ui.Scroll(c.Key("update-notes")).Grow(1).Shrink(1).MinHeight(0).TrackScroll(&p.updateScroll).Children(func() {
			ui.Column(c).PaddingX(design.SpaceX).PaddingY(14).Gap(8).FillWidth().Children(func() {
				ui.Text(c, "更新内容").FontSize(p.sz.Caption).FontWeight(600).TextColor(pal.Faint)
				ui.Box(c).FillWidth().Background(pal.Card()).Border(1, pal.BorderSoft()).Radius(design.RadiusBlock).Padding(12, 15).Children(func() {
					if s.Notes == "" {
						ui.Text(c, "这个版本没有更新说明。").FontSize(p.sz.Body).TextColor(pal.Muted)
						return
					}
					p.updateMD.Theme = p.md.Theme
					markdown.View(c, s.Notes, &p.updateMD)
				})
			})
		})
	}
	ui.Divider(c).Background(pal.Border)
	p.updateBar(c, pal, choices)

	if s.Phase == UpdateReady && p.updateConfirmed && !p.busy() {
		p.updateConfirmed = false
		p.deps.Updates.Restart()
	}
}
func (p *Panel) hasWork() bool {
	return len(p.files.jobs) > 0 || len(p.files.failed) > 0 || p.busy() || p.sess != nil || len(p.results) > 0 || p.source != "" || p.follow != "" || p.notes.text != p.notes.saved
}
func (p *Panel) UpdateChanged() {
	if p.win != nil && p.updating {
		p.win.Invalidate()
	}
}

// updateBar is the update screen's control bar, at the panel's bottom like
// the session's: the quiet choices on the left, the default on the right as
// the run button. Enter takes the choice the keyboard is on.
func (p *Panel) updateBar(c *ui.Context, pal *design.Palette, choices []updateChoice) {
	step := func(d int) { p.updateIdx = (p.updateIdx + d + len(choices)) % len(choices) }
	bar := ui.Row(c.Key("update-bar")).Height(design.ControlBarHeight).Shrink(0).PaddingX(design.SpaceX-8).Gap(2).Focusable().
		OnShortcut(0, ui.KeyTab, func() { step(1) }).
		OnShortcut(ui.Shift, ui.KeyTab, func() { step(-1) }).
		OnShortcut(0, ui.KeyEnter, func() { choices[p.updateIdx].do(p) }).
		// Escape puts it off or closes: the second choice, or the only one.
		OnShortcut(0, ui.KeyEscape, func() { choices[min(1, len(choices)-1)].do(p) })
	take := func(i int) {
		p.updateIdx = i
		choices[i].do(p)
	}
	bar.Children(func() {
		for i := 1; i < len(choices); i++ {
			ch := choices[i]
			chip := ui.Box(c.Key("update-" + ch.label)).PaddingX(9).PaddingY(4).Radius(design.RadiusChip).Cursor(ui.CursorPointer)
			chip.Children(func() {
				t := ui.Text(c, ch.label).FontSize(p.sz.Label)
				switch {
				case i == p.updateIdx:
					t.TextColor(pal.Accent).FontWeight(600)
				case chip.Hovered():
					t.TextColor(pal.Bright)
				default:
					t.TextColor(pal.Muted)
				}
			})
			switch {
			case i == p.updateIdx:
				chip.Background(pal.Chosen()).Border(1, pal.Accent.Alpha(0.32))
			case chip.Hovered():
				chip.Background(pal.Hover()).Border(1, ui.Transparent)
			default:
				chip.Border(1, ui.Transparent)
			}
			if chip.Clicked() {
				take(i)
			}
		}
		ui.Spacer(c)
		run := ui.Row(c.Key("update-" + choices[0].label)).Gap(6).PaddingX(12).PaddingY(4.5).Radius(design.RadiusChip).Background(pal.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		run.Children(func() {
			if p.updateIdx == 0 {
				ui.Text(c, "⏎").FontSize(p.sz.Label).TextColor(pal.AccentText)
			}
			ui.Text(c, choices[0].label).FontSize(p.sz.Label).FontWeight(700).TextColor(pal.AccentText)
		})
		if run.Clicked() {
			take(0)
		}
	})
	if p.focusUpdate {
		bar.Focus()
		p.focusUpdate = false
	}
}
