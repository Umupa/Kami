package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/design"
	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/operator"
	"github.com/Umupa/Kami/internal/plaintext"
	"github.com/Umupa/Kami/internal/session"
)

func (p *Panel) view(c *ui.Context) {
	p.readStream()
	p.sourceText.prepare(&p.source)
	theme, size, blur := "", float32(0), true
	if p.cfg != nil {
		theme, size, blur = p.cfg.Theme, p.cfg.FontSize, p.cfg.Background != "solid"
	}
	dark := c.Theme().Dark
	pal := p.paletteFor(theme, dark)
	if preview := p.previewTheme(pal); preview != "" {
		pal = p.paletteFor(preview, dark)
	}
	p.pal, p.sz = pal, design.SizesFor(size)
	c.SetTheme(design.UITheme(*c.Theme(), pal, p.sz.Body))
	if key := (mdKey{pal, p.sz.Body}); p.mdFor != key {
		p.md.Theme, p.mdFor = design.Markdown(pal, p.sz.Body), key
		p.md.Block = design.FitTables(p.md.Theme)
	}
	c.Root().Background(ui.Transparent)
	c.OnShortcut(ui.Cmd, ui.KeyEqual, func() { p.stepFontSize(1) })
	c.OnShortcut(ui.Cmd, ui.KeyMinus, func() { p.stepFontSize(-1) })
	c.OnShortcut(ui.Cmd, ui.Key0, func() { p.stepFontSize(0) })
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyP, p.togglePin)
	c.OnShortcut(ui.Cmd|ui.Alt, ui.Key0, p.fitHeight)
	background := pal.Background
	if blur && c.Vibrancy() {
		// The desktop shows blurred through the panel's tint.
		background = background.Alpha(0.78)
	}
	if p.setup != nil && !p.updating {
		p.setupView(c, pal, background)
		return
	}
	if !p.updating {
		c.OnShortcut(ui.Cmd, ui.KeyComma, p.OpenModel)
	}
	if p.noteMode() {
		c.OnShortcut(ui.Cmd, ui.KeyN, p.newNote)
		c.OnShortcut(ui.Cmd, ui.KeyP, p.toggleList)
		c.OnShortcut(ui.Cmd, ui.KeyBracketLeft, func() { p.stepNote(-1) })
		c.OnShortcut(ui.Cmd, ui.KeyBracketRight, func() { p.stepNote(1) })
	} else {
		c.OnShortcut(ui.Cmd, ui.KeyPeriod, p.stop)
		c.OnShortcut(ui.Cmd, ui.KeyN, p.reset)
		c.OnShortcut(ui.Cmd, ui.KeyJ, func() { p.switchInput(c) })
		for i := 0; i < 9; i++ {
			c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { p.runMode(i) })
		}
		c.OnShortcut(ui.Cmd, ui.KeyEnter, p.copyAndHide)
		// Cmd-C copies the latest reply, unless the focused input has a
		// selection, which it copies itself.
		c.OnShortcut(ui.Cmd, ui.KeyC, func() { p.copyTurn(-1) })
	}

	maxHeight := float32(p.place.maxHeight)
	if maxHeight <= 0 {
		maxHeight = math.MaxFloat32
	}
	_, windowH := c.Size()
	// The panel is two boxes. The outer one fills the window across, the
	// width being the user's, and at least down to the window's bottom, so
	// that in the one frame before a shrinking window catches up the
	// panel's background, not an empty strip, shows below the content. The
	// inner one is the content at its own height, which its Draw reads in
	// the very frame it is laid out, and the window follows at once.
	// Unclaimed background moves the window; interactive descendants keep
	// their own pointer handling for editing, selection, controls and splits.
	panel := ui.Column(c).FillWidth().MinHeight(min(windowH, maxHeight)).Shrink(0).
		Background(background).Radius(design.RadiusPanel).Border(panelBorder, pal.Edge).Clip().DragWindow()
	if p.fixedLayout() {
		panel.Height(float32(p.fixedHeight))
	}
	panel.Children(func() {
		content := ui.Column(c.Key("content")).MaxHeight(maxHeight).Shrink(0)
		p.fillerH, p.resultH = 0, 0
		p.resultRowsH, p.resultRows = 0, 0
		switch shown := p.target(); {
		case p.fixedLayout():
			content.Grow(1).Shrink(1).MinHeight(0)
		case shown > 0:
			// The content is at least as tall as the panel holds and the
			// window is, the filler taking what it has to spare, so that
			// the control bar keeps to the bottom. With a
			// result, it keeps within the window too, not yet resized,
			// which AppKit does later when busy: the result gives way, its
			// scroll range telling how much, and the control bar stays
			// in view.
			if p.sess != nil && !p.noteMode() {
				content.Height(min(shown, windowH, maxHeight))
			} else {
				content.MinHeight(min(max(shown, windowH), maxHeight))
			}
		}
		// After the children, so that the filler's height is this frame's.
		content.DrawOver(func(_ *ui.Painter, r ui.Rect) {
			if p.measureUnderSource(r.H) && p.sourceHeight > 0 {
				c.Invalidate() // the source keeps to the new room next frame
			}
			p.fit(r.H)
			if p.traceLayoutEnabled && p.sess != nil {
				p.traceLayout("paint", "frame_ns", c.Now().UnixNano(), "window_h", windowH,
					"content_h", r.H, "target", p.target(),
					"fixed", p.fixedHeight, "natural", p.natural, "source_h", p.sourceH,
					"result_h", p.resultH, "filler_h", p.fillerH, "under_source", p.underSource,
					"scroll_y", p.list.scroll.Y, "scroll_max", p.list.scroll.MaxY,
					"follow", p.list.FollowEnd)
			}
		})
		content.Children(func() {
			if p.updating {
				p.updateView(c, pal)
				return
			}
			if p.noteMode() {
				p.noteView(c, pal)
				p.filler(c)
				ui.Divider(c).Background(pal.Border)
				p.controlBar(c, pal)
				return
			}
			// Content above, controls below: the bar is always the last
			// row, so the run button and the pin keep their place as a
			// result comes; the splitter alone parts the source and it.
			p.sourceView(c, pal)
			if p.shortcutWarning != "" {
				ui.Text(c, p.shortcutWarning).TextColor(pal.DangerText()).FontSize(p.sz.Caption).Padding(4, design.SpaceX)
			}
			p.menuView(c, pal)
			if p.sess == nil {
				p.filler(c)
			}
			p.splitter(c, pal)
			if p.sess != nil {
				p.resultView(c, pal)
				p.filler(c)
				if p.stale() {
					p.staleBanner(c, pal)
				}
			}
			if p.notice != "" {
				if p.sess != nil {
					ui.Divider(c).Background(pal.Border)
				}
				ui.Text(c, p.notice).FontSize(p.sz.Label).TextColor(pal.Muted).
					PaddingX(design.SpaceX).PaddingY(12)
			}
			if p.sess != nil || p.notice != "" {
				ui.Divider(c).Background(pal.Border)
			}
			if p.followShown() {
				p.followRow(c, pal)
			}
			p.controlBar(c, pal)
		})
	})
}

// fit makes the window as tall as the content was laid out, and measures
// the content's own height, excluding the filler and spare space inside
// the result viewport. The panel only grows within a session (least): a
// retry, a mode with a shorter result or notes do not shrink it, until a
// new session or fitHeight. A height the user set by resizing stays.
func (p *Panel) fit(contentH float32) {
	p.panelH = contentH
	if p.fixedLayout() && (p.sess != nil || p.noteMode()) {
		return
	}
	natural := contentH - p.fillerH
	switch {
	case p.updating:
		// The notes keep within the window, as tall as it was; what they
		// scroll by is content too.
		natural += p.updateScroll.MaxY
	case p.sess != nil && !p.noteMode():
		if n := len(p.sess.Turns); n > 0 && p.resultRows == n {
			// List's viewport can still have the height of an older reply
			// or an estimate for a new row. Only the painted rows are content.
			natural += p.resultRowsH + 2*design.SpaceResultY + float32(n-1)*design.SpaceTurns - p.resultH
		} else {
			natural += p.list.scroll.MaxY
		}
	}
	p.natural = int(math.Ceil(float64(natural)))
	if p.natural <= 0 || p.fixedLayout() {
		return
	}
	if p.noteMode() {
		// A note is as tall as its text: what the modes held does not
		// leave space under it.
		p.noteH = min(p.natural, p.place.maxHeight)
	} else {
		p.least = max(p.least, min(p.natural, p.place.maxHeight))
	}
	// The window goes to the panel's height in one step, not to the content
	// laid out, which keeps within the window as it was. It does not glide:
	// each resize shows the last frame stretched or shifted until one of the
	// new size is drawn, and a resize every frame reads as flicker.
	p.resizeTo(int(p.target()))
}

// resizeTo asks the window for height h, which the panel then takes as its
// own rather than the user's.
func (p *Panel) resizeTo(h int) {
	if h == p.height {
		return
	}
	p.height = h
	b := p.place.bounds(h)
	p.ask(b.Height)
	p.traceLayout("resize-request", "bounds", b)
	p.resize(b)
}

// measureUnderSource takes what the content drew under the source but the
// filler and the reply, which give way, and reports whether it changed.
func (p *Panel) measureUnderSource(contentH float32) bool {
	if p.noteMode() {
		return false
	}
	under := contentH - p.sourceH - p.fillerH - p.resultH
	if math.Abs(float64(under-p.underSource)) < 0.5 {
		return false
	}
	p.underSource = under
	return true
}

// target is the height the panel goes to: a note's own, or what the modes
// held.
func (p *Panel) target() float32 {
	if p.noteMode() {
		return float32(p.noteH)
	}
	return float32(p.least)
}

// filler takes the height the panel holds beyond its content, under what
// would otherwise grow into it, and keeps the control bar at the bottom.
func (p *Panel) filler(c *ui.Context) {
	// A result or note fills a fixed panel itself; a source still needs
	// the filler to keep the control bar at the bottom.
	if p.fixedLayout() && (p.sess != nil || p.noteMode()) {
		return
	}
	ui.Box(c.Key("filler")).Grow(1).Draw(func(_ *ui.Painter, r ui.Rect) { p.fillerH = r.H })
}

// fitHeight makes the panel as tall as its content now (Option-Cmd-0): it
// drops the height the user resized it to and what it held beyond its
// content.
func (p *Panel) fitHeight() {
	p.fixedHeight = 0
	p.least = p.natural
}

// fits reports whether the panel is as tall as its content, give or take a
// line.
func (p *Panel) fits() bool {
	if p.fixedHeight > 0 {
		return false
	}
	return p.noteMode() || p.least-p.natural < int(p.sz.Body*design.LineHeightBody)
}

// fixedLayout reports whether the panel keeps the height the user resized
// it to, rather than following its content, including an empty panel. The
// update screen sets that height aside: its notes show whole, however
// short the panel was made.
func (p *Panel) fixedLayout() bool {
	return p.fixedHeight > 0 && !p.updating
}

func (p *Panel) sourceView(c *ui.Context, pal *design.Palette) {
	// Only the result shrinks when the panel reaches its height limit.
	in := ui.TextAreaBufferBase(c.Key("source"), p.sourceText.buf).Bind(&p.sourceIn).Shrink(0).
		Placeholder("输入或粘贴，/ 查看命令").Label("原文").
		FontSize(p.sz.Source).LineHeight(design.LineHeightSource).TextColor(pal.Bright).
		PaddingX(design.SpaceX).PaddingY(design.SpaceSourceY).
		TextRanges(p.commandRanges(c, pal)...).
		OnPaste(func(text string) bool { return p.sourceText.paste(&p.source, text) }).
		OnTextKey(func(k ui.TextKey) bool {
			p.sourceText.prepare(&p.source)
			if k.Mods == ui.Cmd && k.Key == ui.KeyZ && p.sourceText.undoPaste(&p.source) {
				return true
			}
			if p.menuKey(k, p.pal) {
				return true
			}
			switch {
			case k.Key == ui.KeyEnter && k.Mods == 0:
				if p.sess != nil && p.sess.Last().Status == session.Failed && !p.stale() {
					p.retry()
				} else {
					p.run()
				}
				return true
			case k.Key == ui.KeyEnter && k.Mods == ui.Cmd:
				p.copyAndHide()
				return true
			case k.Key >= ui.Key1 && k.Key <= ui.Key9 && k.Mods == ui.Cmd:
				p.runMode(int(k.Key - ui.Key1))
				return true
			case k.Key == ui.KeyTab && k.Mods == 0:
				p.cycleMode(1)
				return true
			case k.Key == ui.KeyTab && k.Mods == ui.Shift:
				p.cycleMode(-1)
				return true
			case k.Key == ui.KeyC && k.Mods == ui.Cmd && !p.sourceSelected:
				p.copyTurn(-1)
				return true
			}
			return false
		})
	if p.sourceHeight > 0 {
		in.Height(p.clampSource(p.sourceHeight))
	} else {
		in.Lines(1, p.sourceLines())
	}
	p.sourceBox = in.Bounds()
	in.Draw(func(_ *ui.Painter, r ui.Rect) { p.sourceH = r.H })
	if p.caretToEnd {
		n := p.sourceText.buf.Len()
		in.SetTextSelection(n, n)
		p.caretToEnd = false
	}
	start, end := in.TextSelection()
	p.sourceSelected = start != end
	p.sourceText.anchor, p.sourceText.head = start, end
	if p.sourceText.paged() {
		e := &p.sourceText
		ui.Row(c).Gap(8).Padding(5, design.SpaceX).Background(pal.Card()).BorderWidth(1, 0, 0, 0).BorderColor(pal.BorderSoft()).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("分段编辑 · %d/%d · 执行全文", e.page+1, len(e.bounds)-1)).FontSize(p.sz.Caption).TextColor(pal.Muted)
			ui.Spacer(c)
			if e.page > 0 {
				setupButton(c, pal, "上一段", p.sz.Caption, quiet, func() { e.move(-1); p.sourceIn.Focus() })
			}
			if e.page+2 < len(e.bounds) {
				setupButton(c, pal, "下一段", p.sz.Caption, quiet, func() { e.move(1); p.sourceIn.Focus() })
			}
			setupButton(c, pal, "复制全文", p.sz.Caption, outline, func() { p.writeClipboard(p.source) })
		})
	}
}

// switchInput moves the keyboard between the source and the follow-up
// (Cmd-J), into the source after its text.
func (p *Panel) switchInput(c *ui.Context) {
	if p.sess != nil && !p.followIn.Focused(c) {
		p.followIn.Focus()
		return
	}
	p.sourceIn.Focus()
	p.caretToEnd = true
}

// translateTarget is where translation goes for the source as typed: into
// the foreign language from text mostly in Chinese, into my language from
// anything else. It only labels the mode; the model decides.
func (p *Panel) translateTarget() string {
	if p.cfg == nil {
		return ""
	}
	if p.targetSource != p.source || p.targetMine != p.cfg.MyLanguage || p.targetForeign != p.cfg.ForeignLanguage {
		p.targetSource, p.targetMine, p.targetForeign = p.source, p.cfg.MyLanguage, p.cfg.ForeignLanguage
		p.targetValue = p.detectTarget()
	}
	return p.targetValue
}

func (p *Panel) detectTarget() string {
	if p.cfg == nil || strings.TrimSpace(p.source) == "" {
		return ""
	}
	var han, letters int
	for _, r := range p.source {
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.IsLetter(r):
			letters++
		}
	}
	mine := p.cfg.MyLanguage
	chineseIsMine := strings.Contains(mine, "中文") || strings.Contains(mine, "汉") || strings.Contains(strings.ToLower(mine), "chinese")
	if chineseIsMine && han*2 >= letters {
		return p.cfg.ForeignLanguage
	}
	return mine
}

// stale reports a result that no longer matches the source or the mode: it
// stays until the user runs again, never refreshed on its own (F5.7).
func (p *Panel) stale() bool {
	if p.sess == nil || p.sess.Busy() || p.sess.Operator || len(p.modes) == 0 || p.noteMode() {
		return false
	}
	return p.sess.Turns[0].Ask != p.source || p.sess.Mode.ID != p.modes[p.modeIdx].ID
}

// staleBanner marks a retained result whose source or mode has changed.
func (p *Panel) staleBanner(c *ui.Context, pal *design.Palette) {
	bar := ui.Row(c.Key("stale-banner")).FillWidth().Shrink(0).
		Background(pal.WarningFill()).BorderWidth(1, 0, 0, 0).BorderColor(pal.Warning().Alpha(0.28)).
		Padding(6, design.SpaceX).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	bar.Children(func() {
		statusDot(c, pal.Warning())
		ui.Text(c, "原文已修改 · 以上为上次结果").FontSize(p.sz.Caption).FontWeight(600).TextColor(pal.Text)
		ui.Spacer(c)
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			setupKeycap(c, pal, "⏎", p.sz.Caption)
			ui.Text(c, "更新").FontSize(p.sz.Caption).TextColor(pal.Muted)
		})
	})
	if bar.Clicked() {
		p.run()
	}
}

// sourceLines is how many lines the source grows to before it scrolls: 30%
// of the visible height on its own, three lines once there is a result, which
// is what the user reads; the divider gives it more.
func (p *Panel) sourceLines() int {
	if p.sess != nil {
		return 3
	}
	visible := float32(p.place.work.Height)
	if visible <= 0 {
		visible = float32(p.place.maxHeight) / design.PanelMaxRatio
	}
	line := float32(p.sz.Source * design.LineHeightSource)
	return max(3, int(visible*design.SourceMaxRatio/line))
}

// cycleMode moves to the next mode (Tab) or the one before (Shift-Tab),
// notes being the last.
func (p *Panel) cycleMode(step int) {
	n := len(p.modes) + 1
	p.setMode((p.modeIdx + step + n) % n)
}

// followShown reports whether the follow-up row shows: after a result of
// a model, in a mode or in an operator session.
func (p *Panel) followShown() bool {
	if p.sess == nil || p.unconfigured() || len(p.sess.Turns) == 1 && p.sess.Last().Status == session.Failed && strings.TrimSpace(p.sess.Last().Reply) == "" {
		return false
	}
	if p.operatorSession() {
		return true
	}
	return !p.operatorActive() && p.sess != nil
}

// controlBar is the panel's last row in every state: the modes on the
// left, the latest turn's actions, the run button and the pin on the
// right. The pin is always last, the run button just before it, so neither
// moves as a result comes.
func (p *Panel) controlBar(c *ui.Context, pal *design.Palette) {
	ui.Row(c.Key("bar")).Height(design.ControlBarHeight).Shrink(0).PaddingX(design.SpaceX - 8).Gap(2).Children(func() {
		switch {
		case p.noteMode():
			p.modeTabs(c, pal)
			ui.Spacer(c)
			p.noteBar(c, pal)
		case p.operatorSession():
			p.operatorPill(c, pal)
			ui.Spacer(c)
			p.latestActions(c, pal)
		case p.operatorActive():
			p.operatorPill(c, pal)
			ui.Spacer(c)
			p.runButton(c, pal)
		case p.sess == nil:
			p.modeTabs(c, pal)
			ui.Spacer(c)
			p.barSlot(c, func() {
				if p.sess == nil && p.source == "" {
					p.kbd(c, pal, "tab", "模式")
				}
				p.latestActions(c, pal)
				p.fitButton(c, pal)
				p.runButton(c, pal)
			})
		default:
			p.modeTabs(c, pal)
			ui.Spacer(c)
			p.barSlot(c, func() {
				p.latestActions(c, pal)
				p.fitButton(c, pal)
				// A result of another source or mode, or an operator
				// session the source has left: the next step is to run,
				// in the button's place before the result.
				if p.stale() || p.sess.Operator {
					p.runButton(c, pal)
				}
			})
		}
		p.pinButton(c, pal)
	})
}

// barSlot is a group of the bar's controls that keeps its width.
func (p *Panel) barSlot(c *ui.Context, children func()) {
	ui.Row(c).Shrink(0).Gap(2).Children(children)
}

// modeTabs are the modes and notes; they scroll when the bar is too narrow
// for them.
func (p *Panel) modeTabs(c *ui.Context, pal *design.Palette) {
	ui.ScrollHorizontal(c).Shrink(1).Children(func() {
		ui.Row(c).Gap(2).Children(func() {
			for i, m := range p.modes {
				name := m.Name
				if m.ID == "translate" && i == p.modeIdx {
					if to := p.translateTarget(); to != "" {
						name += " → " + to
					}
				}
				if p.tab(c, pal, m.ID, name, i == p.modeIdx) {
					p.setMode(i)
					p.sourceIn.Focus()
				}
			}
			p.notesChip(c, pal)
		})
	})
}

// tab is one mode's chip, reporting a click.
func (p *Panel) tab(c *ui.Context, pal *design.Palette, key, name string, on bool) bool {
	chip := ui.Box(c.Key(key)).PaddingX(8).PaddingY(4).Radius(design.RadiusChip).Cursor(ui.CursorPointer)
	chip.Children(func() {
		t := ui.Text(c, name).FontSize(p.sz.Label)
		switch {
		case on:
			t.TextColor(pal.Accent).FontWeight(600)
		case chip.Hovered():
			t.TextColor(pal.Bright)
		default:
			t.TextColor(pal.Muted)
		}
	})
	switch {
	case on:
		chip.Background(pal.Chosen())
	case chip.Hovered():
		chip.Background(pal.Hover())
	}
	if key == "notes" {
		chip.MarginStart(6)
	}
	return chip.Clicked()
}

// notesChip is the tab of notes mode, after the modes.
func (p *Panel) notesChip(c *ui.Context, pal *design.Palette) {
	on := p.noteMode()
	if p.tab(c, pal, "notes", "笔记", on) && !on {
		p.setMode(len(p.modes))
	}
}

// kbd shows a key and what it does, as monocode's hints: the key in a chip.
func (p *Panel) kbd(c *ui.Context, pal *design.Palette, key, does string) {
	ui.Row(c).Gap(5).MarginEnd(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, key).FontSize(p.sz.Caption).FontWeight(500).TextColor(pal.Muted).
			Background(pal.Well()).Padding(1, 5).Radius(4).Border(1, pal.Border)
		ui.Text(c, does).FontSize(p.sz.Caption).TextColor(pal.Faint)
	})
}

var pinIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M9.8 2.2l4 4-2.3.9-2.6 2.6.3 2.8-1.2 1.2-2.4-3.5-3.2 3.2M5.6 7.9L2.1 5.5l1.2-1.2 2.8.3 2.6-2.6z"/></svg>`))

// pinButton keeps the panel up while other apps have the keyboard (Cmd-Shift-P).
func (p *Panel) pinButton(c *ui.Context, pal *design.Palette) {
	label := "固定面板 ⌘⇧P"
	if p.pinned {
		label = "取消固定 ⌘⇧P"
	}
	b := ui.Box(c.Key("pin")).Padding(4).Radius(design.RadiusChip).Label(label).Tooltip(label)
	col := pal.Faint
	switch {
	case p.pinned:
		col = pal.Accent
		b.Background(pal.Raised)
	case b.Hovered():
		col = pal.Text
	}
	b.Children(func() { ui.Icon(c, pinIcon).Size(p.sz.Label+1, p.sz.Label+1).TextColor(col) })
	if b.Clicked() {
		p.togglePin()
	}
}

var fitIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3 1.5h10M3 14.5h10M8 4v8M5.5 6.5L8 4l2.5 2.5M5.5 9.5L8 12l2.5-2.5"/></svg>`))

// fitButton shows while the panel is taller or shorter than its content,
// and makes it fit, as a canvas fits its contents to the view.
func (p *Panel) fitButton(c *ui.Context, pal *design.Palette) {
	if p.fits() {
		return
	}
	p.iconButton(c, pal, "fit-height", fitIcon, "适应内容 ⌥⌘0", pal.Faint, p.fitHeight)
}

// runButton runs the source; in operator mode it takes the pill's colors,
// so the bar has one tint. With no model there is nothing to run: Enter
// copies the configuration prompt the panel shows, and the button gives way.
func (p *Panel) runButton(c *ui.Context, pal *design.Palette) {
	if p.unconfigured() {
		btn := ui.Row(c.Key("run-setup")).Gap(5).PaddingX(10).PaddingY(4).MarginStart(4).MarginEnd(4).
			Radius(design.RadiusChip).Background(pal.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("接入模型")
		btn.Children(func() {
			ui.Icon(c, keyIcon).Size(p.sz.Label, p.sz.Label).TextColor(pal.AccentText)
			ui.Text(c, "接入模型").FontSize(p.sz.Label).FontWeight(700).TextColor(pal.AccentText)
		})
		if btn.Clicked() {
			p.OpenModel()
		}
		return
	}
	fill, text := pal.Accent, pal.AccentText
	if p.operatorActive() && !p.noteMode() {
		fill, text = pal.OperatorFill, pal.Operator
	}
	label := "执行"
	run := ui.Row(c.Key("run")).Gap(6).PaddingX(10).PaddingY(4).MarginStart(4).MarginEnd(4).Radius(design.RadiusChip).Background(fill).Cursor(ui.CursorPointer)
	run.Children(func() {
		ui.Text(c, "⏎").FontSize(p.sz.Label).TextColor(text)
		ui.Text(c, label).FontSize(p.sz.Label).FontWeight(700).TextColor(text)
	})
	if run.Clicked() {
		p.run()
	}
}

func (p *Panel) resultView(c *ui.Context, pal *design.Palette) {
	// Let the measured list take its own height and shrink when it exceeds
	// the panel. The filler keeps the rest. Growing this box on a transient
	// scroll range would consume the filler for one frame, making fit count
	// empty space as content and toggling the fit-height button.
	result := ui.Box(c.Key("result")).Shrink(1).MinHeight(0)
	if p.fixedLayout() {
		result.Grow(1)
	}
	if p.stale() {
		result.Opacity(0.72)
	}
	result.Draw(func(_ *ui.Painter, r ui.Rect) { p.resultH = r.H })
	result.Children(func() {
		// FollowAnimation also offsets rows that fit in mygo's List. Only
		// animate once there is an actual scroll range; Reveal handles the
		// appearance of text while the result still fits.
		// List measures its intrinsic height from the previous frame. A
		// new line can temporarily overflow that box while the panel or
		// filler still has room. Keep its top until the current content
		// needs the height limit: least may retain a previous long reply's
		// height while a new reply is short. Decide before ScrollToEnd,
		// since disabling FollowEnd does not cancel a queued request.
		if !p.fixedLayout() && p.natural < p.place.maxHeight {
			p.list.FollowEnd = false
			// Override the list's previous following state and any pending
			// end request even at Y=0, before the next line is measured.
			p.list.ScrollTo(0, ui.Start)
		} else if !p.list.FollowEnd && (p.fixedLayout() || p.panelH >= float32(p.place.maxHeight)-0.5) {
			// The app's own reply is read from its start; a model's
			// reply keeps its end in view.
			p.list.FollowEnd = true
			p.list.ScrollToEnd()
		}
		p.list.FollowAnimation = nil
		if p.list.FollowEnd && p.list.scroll.MaxY > 0.5 {
			p.list.FollowAnimation = &ui.Smooth
		}
		list := ui.List(c, &p.list.ListState, len(p.sess.Turns), func(i int) {
			p.turnView(c, pal, i)
		}).Fill().PaddingX(design.SpaceX).PaddingY(design.SpaceResultY).Gap(design.SpaceTurns).TrackScroll(&p.list.scroll)
		p.fadeEdges(list)
		p.sparkle(c, list, pal)
		if p.list.FollowEnd && !p.list.AtEnd() {
			p.jumpButton(c, pal)
		}
	})
}

// Only the edge strips need varying opacity. One unmodified blit draws
// the center and avoids running a per-pixel shader over the entire view.
type edgeFade struct{ top, bottom float32 }

func (edgeFade) EffectMargin() ui.Point { return ui.Point{} }
func (e edgeFade) PaintEffect(p *ui.Painter, r ui.Rect, b *ui.Bitmap, in ui.Point) {
	scale := p.Scale()
	draw := func(y, h, a float32) {
		if h <= 0 {
			return
		}
		src := ui.Rect{X: in.X, Y: in.Y + y*scale, W: r.W * scale, H: h * scale}
		dst := ui.Rect{X: r.X, Y: r.Y + y, W: r.W, H: h}
		p.ImageRegion(b, src, dst, ui.ImageOptions{Tint: ui.Hex("#ffffff").Alpha(a)})
	}
	top, bottom := min(e.top, r.H/2), min(e.bottom, r.H/2)
	draw(top, r.H-top-bottom, 1)
	for off := float32(0); off < max(top, bottom); off += 1 / scale {
		h := min(1/scale, max(top, bottom)-off)
		t := (off + h/2) / max(top, bottom)
		a := t * t * (3 - 2*t)
		if top > 0 {
			draw(off, h, a)
		}
		if bottom > 0 {
			draw(r.H-off-h, h, a)
		}
	}
}

// fadeEdges fades the result's top while content is scrolled above it, and
// its bottom while content continues below; an edge cutting nothing stays.
func (p *Panel) fadeEdges(list ui.Element) {
	var top, bottom float32
	if s := p.list.scroll; s.MaxY > 0.5 {
		if s.Y > 0.5 {
			top = design.ResultFade
		}
		if s.Y < s.MaxY-0.5 {
			bottom = design.ResultFade
		}
	}
	if top == 0 && bottom == 0 {
		return
	}
	list.Effect(edgeFade{top, bottom})
}

// jumpButton goes back to the latest, and follows it again.
func (p *Panel) jumpButton(c *ui.Context, pal *design.Palette) {
	jump := ui.Box(c.Key("latest")).Size(design.JumpSize, design.JumpSize).Radius(design.JumpSize/2).
		Center().Label("回到底部").
		Background(pal.Background).Border(1, pal.Border).Attach(ui.AnchorBottom, ui.AnchorBottom).Bottom(10)
	arrow := pal.Muted
	if jump.Hovered() {
		arrow = pal.Text
	}
	jump.Children(func() {
		ui.Text(c, "↓").FontSize(p.sz.Caption).TextColor(arrow)
	})
	if jump.Clicked() {
		p.list.ScrollToEnd()
	}
}

func (p *Panel) turnView(c *ui.Context, pal *design.Palette, i int) {
	t := &p.sess.Turns[i]
	turn := ui.Column(c).Gap(10)
	if p.traceLayoutEnabled {
		turn.DrawOver(func(_ *ui.Painter, r ui.Rect) {
			p.traceLayout("turn", "frame_ns", c.Now().UnixNano(), "index", i,
				"bounds", r, "reply_bytes", len(t.Reply), "status", t.Status)
		})
	}
	if !p.fixedLayout() {
		// List's intrinsic size uses cached row heights. Rebuild after
		// measurement so the auto-sized window grows and shrinks without
		// relying on a scroll animation to schedule the next frame.
		height := ui.Local(turn, "measured-height", func() float32 { return 0 })
		turn.Draw(func(_ *ui.Painter, r ui.Rect) {
			p.resultRowsH += r.H
			p.resultRows++
			if *height != r.H {
				*height = r.H
				c.Invalidate()
			}
		})
	}
	turn.Children(func() {
		if i > 0 {
			// A follow-up, as a prompt line in a terminal.
			ui.Row(c).Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Text(c, "❯").FontSize(p.sz.Body).TextColor(pal.Accent).FontWeight(700)
				ui.Text(c, t.Ask).FontSize(p.sz.Body).TextColor(pal.Bright).Grow(1).Selectable()
			})
		}
		switch {
		case t.Reply == "" && t.Status == session.Streaming:
			p.thinking(c, pal)
		case !p.sess.Operator && plainOneLine(t.Reply):
			p.plainStream(c, t.Reply, t.Status == session.Streaming)
		case t.Status == session.Streaming && p.sess.Operator:
			markdown.Stream(c, operator.Visible(t.Reply), &p.md)
		case t.Status == session.Streaming:
			markdown.Stream(c, t.Reply, &p.md)
		case t.Reply != "":
			markdown.View(c, t.Reply, &p.md)
		}
		p.turnNotes(c, pal, i)
		if t.Status == session.Failed {
			p.failure(c, pal, i)
		}
		if i < len(p.sess.Turns)-1 && turn.Hovered() && t.Reply != "" && t.Status != session.Streaming {
			p.turnActions(c, pal, i)
		}
	})
}

// plainOneLine reports a reply Core Text would otherwise shape as one
// unbounded paragraph. Chunking it keeps streaming layout bounded; using
// the same chunks from the first frame avoids a re-layout when it grows.
func plainOneLine(s string) bool {
	if s == "" || strings.ContainsAny(s, "\n`\\*_~<[]|#&") {
		return false
	}
	if strings.HasPrefix(s, "    ") || strings.HasPrefix(s, "\t") || strings.HasPrefix(s, ">") {
		return false
	}
	if len(s) >= 2 && (s[0] == '-' || s[0] == '+') && (s[1] == ' ' || s[1] == '\t') {
		return false
	}
	for i := 0; i < len(s) && s[i] >= '0' && s[i] <= '9'; i++ {
		if i+2 < len(s) && (s[i+1] == '.' || s[i+1] == ')') && (s[i+2] == ' ' || s[i+2] == '\t') {
			return false
		}
	}
	return true
}

// plainStream lays out a plain one-line reply in fixed-size Markdown views.
// Chunk boundaries depend only on bytes already received, so completed
// chunks never move as new text arrives. The last chunk streams with the
// same Reveal as any other reply instead of switching renderers midway.
func (p *Panel) plainStream(c *ui.Context, reply string, streaming bool) {
	const chunk = 3072
	ui.Column(c).Gap(0).Children(func() {
		rest := reply
		for len(rest) > 0 {
			n := splitText(rest, chunk)
			part := rest[:n]
			rest = rest[n:]
			if streaming && rest == "" {
				markdown.Stream(c, part, &p.md)
			} else {
				markdown.View(c, part, &p.md)
			}
		}
	})
}

// turnActions are a historical turn's actions, shown while the pointer is
// over it, floating in its top right corner: out of the layout, so that
// scrolling under the pointer neither resizes rows nor moves text. The
// latest turn's are in the control bar.
func (p *Panel) turnActions(c *ui.Context, pal *design.Palette, i int) {
	t := &p.sess.Turns[i]
	ui.Row(c.Key("actions")).Gap(2).Padding(2).Radius(design.RadiusChip).
		Background(pal.Background).Border(1, pal.Border).
		Attach(ui.AnchorTopRight, ui.AnchorTopRight).Children(func() {
		if t.Undoable {
			p.iconButton(c, pal, "undo", undoIcon, "撤销这次修改 ⌘Z", pal.Operator, func() { p.undoOperator() })
		}
		p.copyAs(c, pal, t)
		p.copyButton(c, pal, i, "复制 Markdown")
	})
}

// thinking shows that a reply is on its way: a pulse, as monocode's.
func (p *Panel) thinking(c *ui.Context, pal *design.Palette) {
	row := ui.Row(c.Key("thinking")).Gap(8)
	pulse := row.Loop("pulse", design.MotionThinking, ui.EaseInOut)
	alpha := 0.35 + 0.55*float32(0.5-0.5*math.Cos(2*math.Pi*float64(pulse)))
	row.Children(func() {
		ui.Text(c, "●").FontSize(p.sz.Caption).TextColor(pal.Accent.Alpha(alpha))
		ui.Text(c, "思考中").FontSize(p.sz.Label).TextColor(pal.Muted.Alpha(alpha + 0.1))
	})
}

// copyButton copies turn i, and says so for a moment.
func (p *Panel) copyButton(c *ui.Context, pal *design.Palette, i int, tip string) {
	icon, col := copyIcon, pal.Muted
	if p.copiedTurn == i && c.Now().Sub(p.copiedAt) < design.MotionCopiedHold {
		icon, tip, col = checkIcon, "已复制", pal.Code
		c.After(design.MotionCopiedHold)
	}
	p.iconButton(c, pal, "copy", icon, tip, col, func() { p.copyTurn(i) })
}

// failure says why a turn failed and what to do next. A rejection that the
// configuration may be behind is copied as a prompt for a coding agent, by
// clicking its line or with ⌘C.
func (p *Panel) failure(c *ui.Context, pal *design.Palette, i int) {
	t := &p.sess.Turns[i]
	title, next := failureText(t.Err)
	var le *llm.Error
	status := 0
	if errors.As(t.Err, &le) && le.Status != 0 {
		status = le.Status
	}
	if fixable(t.Err) && (t.Reply != "" || !strings.Contains(next, "复制")) {
		next = "复制配置提示词"
	}
	fix := fixable(t.Err)
	copied := false
	if fix && p.copiedTurn == i && c.Now().Sub(p.copiedAt) < design.MotionCopiedHold {
		next = "已复制"
		copied = true
		c.After(design.MotionCopiedHold)
	}
	box := ui.Column(c.Key("failure")).FillWidth().Gap(8).Padding(11, 13).Radius(design.RadiusBlock).
		Background(pal.DangerFill()).Border(1, pal.DangerBorder())
	expanded := ui.Local(box, "details", func() bool { return false })
	box.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			errCol := pal.DangerText()
			ui.Icon(c, alertIcon).Size(14, 14).TextColor(errCol)
			ui.Text(c, title).FontSize(p.sz.Label).FontWeight(600).TextColor(pal.Bright)
			if status != 0 {
				ui.Box(c).Background(pal.Danger.Alpha(0.15)).Radius(5).Padding(1.5, 6).Shrink(0).Children(func() {
					ui.Text(c, fmt.Sprintf("HTTP %d", status)).FontFeatures("tnum").FontSize(p.sz.Caption).FontWeight(600).TextColor(errCol)
				})
			}
			ui.Spacer(c)
			if le != nil && t.Host != "" {
				text, chev := "详情", chevronRightIcon
				if *expanded {
					text, chev = "收起", chevronDownIcon
				}
				det := ui.Row(c.Key("failure-details-toggle")).Gap(3).Padding(2, 6).Radius(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				col := pal.Muted
				if det.Hovered() {
					det.Background(pal.Hover())
					col = pal.Bright
				}
				det.Children(func() {
					ui.Text(c, text).FontSize(p.sz.Caption).TextColor(col)
					ui.Icon(c, chev).Size(11, 11).TextColor(col)
				})
				if det.Clicked() {
					*expanded = !*expanded
				}
			}
		})
		if *expanded && le != nil {
			phase := "请求"
			if t.Reply != "" {
				phase = "接收回复"
			}
			ui.Box(c).FillWidth().Background(pal.Field()).Border(1, pal.BorderSoft()).Radius(6).Padding(6, 10).Children(func() {
				ui.Text(c, fmt.Sprintf("%s · %s · %d ms · %s", t.Host, phase, t.Elapsed.Milliseconds(), le.Kind.String())).
					FontFeatures("tnum").TextColor(pal.Muted).FontSize(p.sz.Caption)
			})
		}
		if fix {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				iconActionButton(c, pal, "failure-model", "模型设置", slidersIcon, "", p.sz.Label, chosen, p.OpenModel)
				copyIc, copyCol := copyIcon, pal.Text
				copyBg, copyBorder := pal.Field(), pal.Border
				if copied {
					copyIc, copyCol = checkIcon, pal.Success()
					copyBg, copyBorder = pal.SuccessFill(), pal.Success().Alpha(0.32)
				}
				copyBtn := ui.Row(c.Key("failure-copy")).Gap(5).Padding(5, 10).Radius(7).AlignItems(ui.Center).
					Background(copyBg).Border(1, copyBorder).Cursor(ui.CursorPointer).Label(next)
				if !copied && copyBtn.Hovered() {
					copyBtn.Background(pal.Hover())
					copyCol = pal.Bright
				}
				copyBtn.Children(func() {
					ui.Icon(c, copyIc).Size(12, 12).TextColor(copyCol)
					ui.Text(c, next).FontSize(p.sz.Label).TextColor(copyCol)
				})
				if copyBtn.Clicked() {
					p.writeClipboard(p.agentPrompt())
					p.copiedTurn, p.copiedAt = i, time.Now()
				}
			})
		} else {
			line := ui.Text(c, next).FontSize(p.sz.Label).TextColor(pal.Muted).Cursor(ui.CursorPointer)
			if line.Clicked() && i == len(p.sess.Turns)-1 {
				p.retry()
			}
			if line.Hovered() {
				line.TextColor(pal.Bright)
			}
		}
	})
}

// copyAs is the menu of the other ways to copy a reply.
func (p *Panel) copyAs(c *ui.Context, pal *design.Palette, t *session.Turn) {
	more := p.iconButton(c, pal, "copy-as", moreIcon, "复制为…", pal.Muted, nil)
	more.Menu(func(m *ui.Menu) {
		if m.Item("纯文本").Chosen() {
			p.writeClipboard(plaintext.FromMarkdown(t.Reply))
		}
		if m.Item("富文本").Chosen() {
			p.writeRich(parser.Parse(t.Reply).HTML(), plaintext.FromMarkdown(t.Reply))
		}
		if m.Item("Markdown").Chosen() {
			p.writeClipboard(t.Reply)
		}
	})
}

// Icons of the turn footer, drawn in the text color.
var (
	copyIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="5.5" y="5.5" width="8" height="8" rx="1.6"/><path d="M10.5 3.6V3.2A1.7 1.7 0 0 0 8.8 1.5H4.2A1.7 1.7 0 0 0 2.5 3.2v4.6a1.7 1.7 0 0 0 1.7 1.7h.4"/></svg>`))
	checkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 8.5l3 3 6-7"/></svg>`))
	moreIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6.5l4 4 4-4"/></svg>`))
	retryIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 8a5.5 5.5 0 1 0 1.6-3.9"/><path d="M2.5 2.5v3h3"/></svg>`))
	undoIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 3.5L2.5 6.5l3 3"/><path d="M2.5 6.5h7a4 4 0 0 1 0 8H7"/></svg>`))
)

// iconButton is an icon of a turn's footer, with its name as tooltip and
// label; it brightens on hover.
func (p *Panel) iconButton(c *ui.Context, pal *design.Palette, key string, icon *ui.SVG, tip string, col ui.Color, fn func()) ui.Element {
	b := ui.Box(c.Key(key)).Padding(4).Radius(design.RadiusChip).Label(tip).Tooltip(tip)
	if b.Hovered() {
		b.Background(pal.Raised)
		if col == pal.Muted {
			col = pal.Bright
		}
	}
	size := p.sz.Label + 2
	b.Children(func() { ui.Icon(c, icon).Size(size, size).TextColor(col) })
	if fn != nil && b.Clicked() {
		fn()
	}
	return b
}

// failureText groups failures by the next action the user can take.
func failureText(err error) (title, next string) {
	var le *llm.Error
	if !errors.As(err, &le) {
		return "请求没有完成。", "重试 ⏎"
	}
	switch le.Status {
	case 402:
		return "账户余额或可用额度不足。", "检查计费与额度"
	case 405:
		return "服务不接受这个请求路径。", "检查完整请求地址"
	case 404:
		return "找不到模型或接口。", "核对模型 ID 和请求路径"
	case 401, 403:
		return "认证失败或没有访问权限。", "⌘C 复制提示词"
	case 200:
		return "服务没有返回有效的流式文本。", "核对协议与请求路径"
	}
	switch le.Kind {
	case llm.KindLocal:
		return "无法连接本机模型。", "请启动本机服务后重试"
	case llm.KindProxy:
		return "无法通过代理连接。", "请检查系统代理设置"
	case llm.KindService:
		return "服务暂时不可用或输出中断。", "稍后重试 ⏎"
	case llm.KindTimeout:
		return "模型服务没有及时回应。", "稍后重试 ⏎"
	case llm.KindOffline:
		return "连不上模型服务。", "检查网络后重试 ⏎"
	case llm.KindLimited:
		return "模型服务暂时限制了请求。", "稍后重试 ⏎"
	case llm.KindTLS:
		return "和模型服务的安全连接失败。", "检查网络或代理后重试 ⏎"
	case llm.KindConfig:
		if le == errNoModel {
			return "还没有连接模型。", "⌘N 查看配置提示词"
		}
		return "模型服务拒绝了这个请求。", "⌘C 复制提示词"
	case llm.KindTooLong:
		return "内容超过了模型能处理的长度。", "缩短原文后重试 ⏎"
	}
	return "请求没有完成。", "重试 ⏎"
}

// followRow is the follow-up, a row of its own between the result and the
// control bar, on the result's left edge. It wraps to four lines.
func (p *Panel) followRow(c *ui.Context, pal *design.Palette) {
	ui.Row(c).Shrink(0).Padding(design.FollowPadTop, design.SpaceX, design.FollowPadBottom).Gap(8).AlignItems(ui.Start).Children(func() {
		prompt := pal.Faint
		if p.followIn.Focused(c) {
			prompt = pal.Accent
		}
		// The input's line height, so the prompt sits on its first line.
		ui.Text(c, "❯").FontSize(p.sz.Body).LineHeight(design.LineHeightSource).FontWeight(700).TextColor(prompt)
		in := ui.TextAreaBase(c.Key("follow"), &p.follow).Bind(&p.followIn).Grow(1).
			Lines(1, 4).Placeholder("追问…").Label("追问").
			FontSize(p.sz.Body).LineHeight(design.LineHeightSource).TextColor(pal.Bright).
			OnTextKey(func(k ui.TextKey) bool {
				switch {
				case k.Key == ui.KeyEnter && k.Mods == 0:
					p.follow = k.Text()
					if p.follow == "" && p.sess.Last().Status == session.Failed {
						p.retry()
					} else {
						p.send()
					}
					return true
				case k.Key == ui.KeyEnter && k.Mods == ui.Cmd:
					p.copyAndHide()
					return true
				case k.Key >= ui.Key1 && k.Key <= ui.Key9 && k.Mods == ui.Cmd:
					p.runMode(int(k.Key - ui.Key1))
					return true
				case k.Key == ui.KeyC && k.Mods == ui.Cmd && !p.followSelected:
					p.copyTurn(-1)
					return true
				case k.Key == ui.KeyZ && k.Mods == ui.Cmd && k.Text() == "":
					return p.undoOperator()
				}
				return false
			})
		start, end := in.TextSelection()
		p.followSelected = start != end
	})
}

// latestActions are the latest turn's icons, in the control bar: undo,
// regenerate, the copy menu and copy (Cmd-C). They show once its reply is
// done.
func (p *Panel) latestActions(c *ui.Context, pal *design.Palette) {
	if p.sess == nil || len(p.sess.Turns) == 0 {
		return
	}
	i := len(p.sess.Turns) - 1
	t := &p.sess.Turns[i]
	if t.Status == session.Streaming {
		return
	}
	if t.Status == session.Failed && t.Reply == "" {
		btn := ui.Row(c.Key("bar-retry")).Gap(5).PaddingX(10).PaddingY(4).MarginStart(4).MarginEnd(4).
			Radius(design.RadiusChip).Background(pal.Chosen()).Border(1, pal.Accent.Alpha(0.32)).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Label("重试")
		btn.Children(func() {
			ui.Icon(c, retryIcon).Size(p.sz.Label, p.sz.Label).TextColor(pal.Accent)
			ui.Text(c, "重试").FontSize(p.sz.Label).FontWeight(600).TextColor(pal.Accent)
		})
		if btn.Clicked() {
			p.retry()
		}
		return
	}
	if t.Reply == "" {
		return
	}
	if t.Undoable {
		p.iconButton(c, pal, "undo", undoIcon, "撤销这次修改 ⌘Z", pal.Operator, func() { p.undoOperator() })
	}
	if !t.Local {
		p.iconButton(c, pal, "retry", retryIcon, "重新生成", pal.Muted, p.retry)
	}
	p.copyAs(c, pal, t)
	tip := "复制 Markdown ⌘C"
	p.copyButton(c, pal, i, tip)
}

// turnNotes says how a turn was sent, under its reply.
func (p *Panel) turnNotes(c *ui.Context, pal *design.Palette, i int) {
	t := &p.sess.Turns[i]
	var notes []string
	if t.Dropped > 0 {
		notes = append(notes, fmt.Sprintf("省略了之前 %d 轮", t.Dropped))
	}
	if t.Parts > 1 {
		notes = append(notes, fmt.Sprintf("分 %d 段处理", t.Parts))
	}
	if len(notes) > 0 {
		ui.Text(c, strings.Join(notes, " · ")).FontSize(p.sz.Caption).TextColor(pal.Faint)
	}
}

// copyTurn copies a turn's reply as Markdown; -1 is the latest turn. With
// no model, the app's own reply copies the prompt that configures one, and
// so does a rejected request, which the agent reproduces with `Kami check`.
func (p *Panel) copyTurn(i int) {
	if p.sess == nil {
		return
	}
	if i < 0 {
		i = len(p.sess.Turns) - 1
	}
	t := &p.sess.Turns[i]
	switch {
	case t.Status == session.Failed && t.Reply == "" && fixable(t.Err):
		p.writeClipboard(p.agentPrompt())
	case t.Reply != "":
		p.writeClipboard(t.Reply)
	default:
		return
	}
	p.copiedTurn, p.copiedAt = i, time.Now()
}

// mdKey is what the Markdown theme depends on.
type mdKey struct {
	pal  *design.Palette
	size float32
}

// stepFontSize makes the text a point larger or smaller, or, at 0, the
// default size, and keeps it in config.json (Cmd-=, Cmd--, Cmd-0).
func (p *Panel) stepFontSize(step float32) {
	size := p.sz.Body + step
	if step == 0 {
		size = design.FontBody
	}
	size = max(design.MinFontSize, min(size, design.MaxFontSize))
	p.setConfig("fontSize", size, func(c *config.Config) { c.FontSize = size })
}

// togglePin keeps the panel up while other apps have the keyboard, or lets
// it hide with them again (Cmd-P).
func (p *Panel) togglePin() {
	p.pinned = !p.pinned
	p.applyLevel()
}

// onTop reports whether the panel floats above other apps' windows. It does
// but while held for the permission step, where System Settings and macOS's
// prompts must come in front of it; a pin floats it then too. At the normal
// level, the window of the app the user just switched to can cover the panel
// as it shows.
func (p *Panel) onTop() bool { return p.pinned || !p.heldOpen }

// applyLevel puts the window at the level onTop says.
func (p *Panel) applyLevel() {
	if p.win != nil {
		p.win.SetAlwaysOnTop(p.onTop())
	}
}

// setConfig writes one setting through operator mode's edits, and shows it
// at once, before the store reloads the file.
func (p *Panel) setConfig(path string, value any, apply func(*config.Config)) {
	data, _ := json.Marshal(value)
	if p.deps.Operator.Apply != nil {
		if _, err := p.deps.Operator.Apply(p.deps.Store.Original(), []config.Op{{Path: path, Value: data}}); err != nil {
			p.notice = "没有保存：" + err.Error()
			return
		}
	}
	if p.cfg != nil {
		cfg := *p.cfg
		apply(&cfg)
		p.cfg = &cfg
	}
}
