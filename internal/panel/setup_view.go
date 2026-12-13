package panel

import (
	"fmt"
	"math"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/design"
	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/operator"
)

var (
	fox               = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 36 36"><path fill="currentColor" fill-rule="evenodd" d="M3 3L13 9H23L33 3L30 19L18 31L6 19Z M8 14L11 19L15 22L14 17Z M28 14L22 17L21 22L25 19Z"/></svg>`))
	keyIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><circle cx="5.5" cy="8" r="3"/><path d="M8.5 8h5.5M12 8v2.2M14 8v1.6"/></svg>`))
	localIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><rect x="2.2" y="3" width="11.6" height="8" rx="1.6"/><path d="M5.5 13.5h5M8 11v2.5"/></svg>`))
	gatewayIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.2 13.8 5.2 8 8.2 2.2 5.2Z"/><path d="M2.2 8.2 8 11.2 13.8 8.2"/><path d="M2.2 11 8 14 13.8 11"/></svg>`))
	agentIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="2.5" width="12" height="11" rx="2"/><path d="M5 6.5 7 8.5 5 10.5M8.5 10.5H11"/></svg>`))
	shieldIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2 13 4v3.8c0 3.1-2.1 5.3-5 6.2-2.9-.9-5-3.1-5-6.2V4Z"/></svg>`))
	closeIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M4.5 4.5l7 7M11.5 4.5l-7 7"/></svg>`))
	externalIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><path d="M6.5 3.5h6v6M12.5 3.5l-7 7"/></svg>`))
	slidersIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round"><path d="M2.5 4.5h11M2.5 11.5h11"/><circle cx="6" cy="4.5" r="1.6" fill="currentColor"/><circle cx="10" cy="11.5" r="1.6" fill="currentColor"/></svg>`))
	fileIcon          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4 2.2h5.2L12.5 5.5v8.3a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V3.2a1 1 0 0 1 1-1Z"/><path d="M9 2.3v3.4h3.4"/></svg>`))
	sampleIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 4.5h6M5.5 3v1.5M4 4.5c.4 2.2 1.8 4 3.8 5M7 4.5c-.5 2-1.8 3.8-4 5"/><path d="M9.5 13l2-6 2 6M10.1 11.2h2.8"/></svg>`))
	noteEditIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M11.4 2.6l2 2-7.2 7.2-2.7.7.7-2.7Z"/><path d="M3 13.8h10"/></svg>`))
	folderIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 4.4A1.2 1.2 0 0 1 3.4 3.2h3.1l1.4 1.6h4.7a1.2 1.2 0 0 1 1.2 1.2v5.8a1.2 1.2 0 0 1-1.2 1.2H3.4a1.2 1.2 0 0 1-1.2-1.2Z"/></svg>`))
	checkCircleIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.8"/><path d="M5.4 8.2 7.2 10 10.8 6.2"/></svg>`))
	alertIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.8"/><path d="M8 5.2v3.3M8 10.8v.1"/></svg>`))
	accessibilityIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><path d="M3 4.5h10M3 8h6.5M3 11.5h5"/><path d="M11.5 7.5v5M10 7.5h3M10 12.5h3"/></svg>`))
	keyboardIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3.5" width="12" height="9" rx="1.8"/><path d="M4.5 6.5h.5M7.5 6.5h1M11 6.5h.5M5 9.8h6"/></svg>`))
	cropIcon          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 5.5V3.5a1 1 0 0 1 1-1h2M10.5 2.5h2a1 1 0 0 1 1 1v2M13.5 10.5v2a1 1 0 0 1-1 1h-2M5.5 13.5h-2a1 1 0 0 1-1-1v-2"/></svg>`))
	chevronRightIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M6 4l4 4-4 4"/></svg>`))
	chevronDownIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6l4 4 4-4"/></svg>`))
)

type buttonStyle int

const (
	quiet buttonStyle = iota
	chosen
	primary
	outline
)

func setupButton(c *ui.Context, pal *design.Palette, label string, size float32, style buttonStyle, fn func()) ui.Element {
	return iconActionButton(c, pal, label, label, nil, "", size, style, fn)
}

func iconActionButton(c *ui.Context, pal *design.Palette, key, label string, icon *ui.SVG, kbd string, size float32, style buttonStyle, fn func()) ui.Element {
	w, _ := c.Size()
	compact := w < 540
	dx, dy := float32(10), float32(5.5)
	if style == primary {
		dx, dy = 13, 6.5
	}
	if compact {
		dx, dy = 7, 4.5
		if style == primary {
			dx, dy = 10, 5.5
		}
	}
	b := ui.Row(c.Key(key)).Focusable().Label(label).Radius(7).Padding(dy, dx).Gap(5).AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer).
		OnClick(fn).OnShortcut(0, ui.KeyEnter, fn).OnShortcut(0, ui.KeySpace, fn)
	col := pal.Muted
	iconCol := pal.Faint
	switch style {
	case primary:
		b.Background(pal.Accent).Border(1, pal.Accent)
		col, iconCol = pal.AccentText, pal.AccentText
	case chosen:
		b.Background(pal.Chosen()).Border(1, pal.Accent.Alpha(0.32))
		col, iconCol = pal.Accent, pal.Accent
	case outline:
		b.Background(pal.Field()).Border(1, pal.Border)
		col, iconCol = pal.Bright, pal.Muted
		if b.Hovered() {
			b.Background(pal.Hover())
		}
	default:
		b.Border(1, ui.Transparent)
		if b.Hovered() {
			b.Background(pal.Hover())
			col, iconCol = pal.Bright, pal.Text
		}
	}
	if b.FocusVisible() {
		b.Border(1, pal.Accent)
	}
	b.Children(func() {
		if icon != nil {
			sz := min(size+1, 14)
			ui.Icon(c, icon).Size(sz, sz).TextColor(iconCol)
		}
		t := ui.Text(c, label).FontSize(size).TextColor(col)
		if style != quiet {
			t.FontWeight(600)
		}
		if kbd != "" {
			ui.Text(c, kbd).FontSize(max(size-1, 10)).TextColor(col.Alpha(0.75))
		}
	})
	return b
}

func selected(on bool) buttonStyle {
	if on {
		return chosen
	}
	return quiet
}

func setupKeycap(c *ui.Context, pal *design.Palette, label string, size float32) {
	ui.Box(c).Background(pal.Well()).Border(1, pal.Border).Radius(5).Padding(1.5, 6).Shrink(0).Children(func() {
		ui.Text(c, label).FontSize(size).FontWeight(500).TextColor(pal.Muted)
	})
}

func monoBadge(c *ui.Context, pal *design.Palette, label string, size float32) {
	ui.Box(c).Background(pal.Well()).Border(1, pal.BorderSoft()).Radius(5).Padding(1.5, 6).Shrink(0).Children(func() {
		ui.Text(c, label).Font(design.CodeFamily).FontFeatures("tnum").FontSize(size).TextColor(pal.Muted)
	})
}

func statusDot(c *ui.Context, col ui.Color) {
	ui.Box(c).Size(6, 6).Radius(3).Background(col).Shrink(0)
}

func statusBadge(c *ui.Context, pal *design.Palette, dotCol, bg, border, textCol ui.Color, mono, label string, size float32) {
	ui.Row(c).Background(bg).Border(1, border).Radius(6).Padding(3, 8).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		if dotCol.A > 0 {
			statusDot(c, dotCol)
		}
		if mono != "" {
			ui.Text(c, mono).Font(design.CodeFamily).FontSize(size).FontWeight(600).TextColor(pal.Bright).MaxLines(1)
		}
		if label != "" {
			ui.Text(c, label).FontSize(size).FontWeight(500).TextColor(textCol).MaxLines(1)
		}
	})
}

func alertBanner(c *ui.Context, pal *design.Palette, title, detail string, size float32) {
	errCol := pal.DangerText()
	ui.Row(c).FillWidth().Background(pal.DangerFill()).Border(1, pal.DangerBorder()).Radius(design.RadiusBlock).Padding(9, 12).Gap(9).AlignItems(ui.Start).Shrink(0).Children(func() {
		ui.Box(c).Padding(2, 0, 0, 0).Shrink(0).Children(func() {
			ui.Icon(c, alertIcon).Size(14, 14).TextColor(errCol)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			if title != "" {
				ui.Text(c, title).FontSize(size).FontWeight(600).TextColor(errCol).LineHeight(1.4)
			}
			if detail != "" {
				ui.Text(c, detail).Font(design.CodeFamily).FontSize(max(size-0.5, 10.5)).TextColor(errCol).LineHeight(1.45)
			}
		})
	})
}

func endpointHost(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Host
}

type segItem struct {
	key, label string
	icon       *ui.SVG
	on         bool
	click      func()
	left       func()
	right      func()
}

func segmentedControl(c *ui.Context, pal *design.Palette, key string, items []segItem, size float32, trackBg ui.Color, fullWidth, compact bool) {
	pad, gap := float32(2.5), float32(2)
	if compact {
		pad, gap = 2, 1
	}
	track := ui.Row(c.Key(key)).Background(trackBg).Border(1, pal.BorderSoft()).Radius(8).Padding(pad).Gap(gap).AlignItems(ui.Center)
	if fullWidth {
		track.FillWidth()
	}
	if compact {
		track.Wrap()
	}
	track.Children(func() {
		for _, it := range items {
			dx, dy := float32(10), float32(5)
			if compact {
				dx, dy = 4.5, 3
			}
			seg := ui.Row(c.Key(it.key)).Focusable().Label(it.label).Radius(6).Padding(dy, dx).Gap(5).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
				OnClick(it.click).OnShortcut(0, ui.KeyEnter, it.click).OnShortcut(0, ui.KeySpace, it.click)
			if fullWidth && !compact {
				seg.Grow(1)
			}
			if it.left != nil {
				seg.OnShortcut(0, ui.KeyLeft, it.left)
			}
			if it.right != nil {
				seg.OnShortcut(0, ui.KeyRight, it.right)
			}
			textCol := pal.Muted
			iconCol := pal.Faint
			switch {
			case it.on:
				seg.Background(pal.SegmentActive()).Border(1, pal.Border)
				textCol, iconCol = pal.Bright, pal.Accent
			case seg.Hovered():
				seg.Background(pal.Hover()).Border(1, ui.Transparent)
				textCol, iconCol = pal.Bright, pal.Muted
			default:
				seg.Border(1, ui.Transparent)
			}
			if seg.FocusVisible() {
				seg.Border(1, pal.Accent)
			}
			seg.Children(func() {
				if it.icon != nil && !compact {
					sz := min(size+1, 14)
					ui.Icon(c, it.icon).Size(sz, sz).TextColor(iconCol)
				}
				t := ui.Text(c, it.label).FontSize(size).TextColor(textCol).MaxLines(1)
				if it.on {
					t.FontWeight(600)
				}
			})
		}
	})
}

func (p *Panel) setupView(c *ui.Context, pal *design.Palette, bg ui.Color) {
	s := p.setup
	w, _ := c.Size()
	maxH := float32(p.place.maxHeight)
	if maxH <= 0 {
		maxH = 612
	}
	size := p.sz.Label
	captionSize := p.sz.Caption
	compact := w < 540
	inset, gap := float32(22), float32(12)
	if compact {
		inset, gap = 10, 6
	}

	action, run := "测试并使用", p.testModel
	primaryKbd := "⏎"
	primaryStyle := primary
	switch s.tab {
	case permissionsTab:
		action, run = "完成", p.closeSetup
	case successTab:
		action, run = "开始使用", p.closeSetup
		if strings.TrimSpace(p.source) != "" && !p.noteMode() {
			action, run = "处理原文", func() { p.closeSetup(); p.run() }
		}
	case sampleTab:
		action, run = "接入模型", p.OpenModel
	case agentTab:
		action, run = "复制配置提示词", func() {
			p.writeClipboard(p.agentPrompt())
			s.copied = true
		}
	case localTab, subscriptionTab:
		if len(s.choices) > 0 && s.draft.Endpoint == "" && !s.details {
			action, run = "选择模型", func() { s.problem = "请先从列表中选择模型" }
		} else if s.tab == localTab && s.draft.Endpoint == "" && !s.details {
			action, run = "重新查找", p.discover
		} else if s.draft.Endpoint == "" && !s.details {
			action, run = "检查本机网关", p.discover
		}
	}
	if s.cancel != nil {
		action, run = "取消", s.invalidate
		primaryKbd = ""
		primaryStyle = outline
	}
	if s.saving {
		action, run = "正在保存…", func() {}
		primaryKbd = ""
	}

	c.OnShortcut(0, ui.KeyEnter, run)
	c.OnShortcut(0, ui.KeyEscape, func() {
		switch {
		case s.saving:
			return
		case s.cancel != nil:
			s.invalidate()
		case s.expanded:
			s.expanded = false
		case s.tab == sampleTab:
			p.selectTab(s.back)
		default:
			p.closeSetup()
		}
	})
	c.OnShortcut(ui.Cmd, ui.KeyComma, p.OpenModel)

	wrap := ui.Column(c.Key("setup")).FillWidth().MaxHeight(maxH).Shrink(0).
		Background(bg).Border(1, pal.Edge).Radius(design.RadiusPanel).Clip().DragWindow()
	wrap.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		if h := int(math.Ceil(float64(r.H))); h > 0 {
			p.resizeTo(min(h, int(maxH)))
		}
	})
	wrap.Children(func() {
		// Top brand and utility header.
		headPadY, headPadX := float32(11), float32(20)
		foxSize, brandSize := float32(22), float32(15.5)
		if compact {
			headPadY, headPadX = 6, 10
			foxSize, brandSize = 18, 14
		}
		ui.Row(c).AlignItems(ui.Center).Padding(headPadY, headPadX).Gap(8).Shrink(0).Children(func() {
			ui.Icon(c, fox).Size(foxSize, foxSize).TextColor(pal.Bright)
			ui.Text(c, "Kami").FontSize(brandSize).FontWeight(700).TextColor(pal.Bright)
			ui.Spacer(c)
			if !compact {
				ui.Row(c).AlignItems(ui.Center).Gap(6).MarginEnd(4).Children(func() {
					ui.Text(c, "菜单栏小狐").FontSize(captionSize).TextColor(pal.Muted)
					if sc, err := config.ParseShortcut(p.cfg.Shortcuts.Panel); err == nil && !sc.IsZero() {
						setupKeycap(c, pal, sc.Glyphs(), captionSize)
					}
				})
				ui.Box(c).Width(1).Height(14).Background(pal.BorderSoft()).MarginEnd(2)
			}
			var permIcon, clsIcon *ui.SVG
			if !compact {
				permIcon, clsIcon = shieldIcon, closeIcon
			}
			if s.tab != permissionsTab {
				iconActionButton(c, pal, "header-perms", "权限", permIcon, "", size, quiet, p.OpenPermissions)
			}
			iconActionButton(c, pal, "header-close", "关闭", clsIcon, "", size, quiet, p.closeSetup)
		})
		ui.Divider(c).Background(pal.Border)

		// Scrollable content area hugs its natural height up to maxH.
		ui.Scroll(c.Key(fmt.Sprintf("setup-body-%d", s.tab))).Shrink(1).MinHeight(0).Children(func() {
			bodyPadY := float32(14)
			if compact {
				bodyPadY = 7
			}
			ui.Column(c).Padding(bodyPadY, inset).Gap(gap).FillWidth().Children(func() {
				p.setupHeading(c, pal, compact)
				if p.deps.InstallHint != "" {
					alertBanner(c, pal, p.deps.InstallHint, "", size)
				}
				if p.shortcutWarning != "" {
					alertBanner(c, pal, p.shortcutWarning, "", size)
				}
				if err := p.configErr(); err != nil {
					alertBanner(c, pal, "config.json 有错误", err.Error(), size)
				}

				if s.tab < permissionsTab {
					routeIcons := []*ui.SVG{keyIcon, localIcon, gatewayIcon, agentIcon}
					routeNames := []string{"API Key", "本机模型", "已有订阅", "交给 Agent"}
					items := make([]segItem, len(routeNames))
					for i, name := range routeNames {
						tab := setupTab(i)
						items[i] = segItem{
							key:   fmt.Sprintf("route-%d", i),
							label: name,
							icon:  routeIcons[i],
							on:    tab == s.tab,
							click: func() { p.selectTab(tab) },
							left:  func() { p.selectTab((tab + 3) % 4) },
							right: func() { p.selectTab((tab + 1) % 4) },
						}
					}
					segmentedControl(c, pal, "routes", items, size, pal.Track(), true, compact)
				}

				switch s.tab {
				case sampleTab:
					p.sampleView(c, pal)
				case successTab:
					p.connectedView(c, pal, compact)
				case permissionsTab:
					ui.Text(c, "输入或粘贴文字无需授权。只开启你想使用的功能。").FontSize(size).TextColor(pal.Muted).LineHeight(1.45)
					p.permissionsView(c, pal, compact)
				case agentTab:
					p.agentView(c, pal, compact)
				default:
					p.modelForm(c, pal, compact)
				}

				if s.status != "" {
					ui.Row(c.Key("setup-status")).FillWidth().Background(pal.Chosen().Alpha(0.55)).Border(1, pal.Accent.Alpha(0.24)).Radius(8).Padding(8, 12).Gap(8).AlignItems(ui.Center).Children(func() {
						dot := ui.Box(c).Size(7, 7).Radius(3.5).Background(pal.Accent)
						pulse := dot.Loop("setup-pulse", design.MotionThinking, ui.EaseInOut)
						alpha := 0.55 + 0.45*float32(0.5+0.5*math.Cos(2*math.Pi*float64(pulse)))
						dot.Background(pal.Accent.Alpha(alpha))
						ui.Text(c, s.status).FontSize(size).FontWeight(500).TextColor(pal.Bright)
					})
				}
			})
		})

		if s.problem != "" {
			ui.Box(c.Key("setup-problem")).FillWidth().Padding(0, inset, 10, inset).Shrink(0).Children(func() {
				alertBanner(c, pal, s.problem, "", size)
			})
		}
		ui.Divider(c).Background(pal.Border)

		// Bottom footer bar.
		if compact {
			footSize := min(captionSize, 15.5)
			ui.Column(c.Key("setup-footer")).FillWidth().Gap(5).Padding(6, 10).Shrink(0).Children(func() {
				ui.Row(c).FillWidth().Gap(2).AlignItems(ui.Center).Wrap().Children(func() {
					iconActionButton(c, pal, "foot-config", "打开配置…", nil, "", footSize, quiet, func() { p.openPath(s.path) })
					if s.tab < permissionsTab {
						iconActionButton(c, pal, "foot-sample", "先看示例", nil, "", footSize, quiet, func() { p.selectTab(sampleTab) })
						iconActionButton(c, pal, "foot-notes", "写笔记", nil, "", footSize, quiet, func() { p.closeSetup(); p.setMode(len(p.modes)) })
					}
					if s.tab == apiTab {
						ui.Spacer(c)
						toggle, chev := "连接详情", chevronRightIcon
						if s.details {
							toggle, chev = "收起详情", chevronDownIcon
						}
						iconActionButton(c, pal, "toggle-details-"+toggle, toggle, chev, "", footSize, selected(s.details), func() { s.details = !s.details })
					}
				})
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					if s.tab == apiTab || s.draft.Endpoint != "" {
						note := "测试发 hello，可能计费"
						if p.cfg.Model != nil {
							note = "测试发 hello，可能计费，通过后替换"
						}
						ui.Text(c, note).TextColor(pal.Muted).FontSize(min(captionSize, 14)).LineHeight(1.3).Grow(1).MinWidth(0)
					} else {
						ui.Spacer(c)
					}
					a := iconActionButton(c, pal, "foot-primary", action, nil, primaryKbd, size, primaryStyle, run)
					if s.focus && s.tab != apiTab {
						s.focus = false
						a.Focus()
					}
				})
			})
		} else {
			ui.Row(c.Key("setup-footer")).Wrap().Gap(4).Padding(10, 16).Shrink(0).AlignItems(ui.Center).Children(func() {
				iconActionButton(c, pal, "foot-config", "打开配置…", fileIcon, "", size, quiet, func() { p.openPath(s.path) })
				if s.tab < permissionsTab {
					ui.Box(c).Width(1).Height(14).Background(pal.BorderSoft()).MarginX(2)
					iconActionButton(c, pal, "foot-sample", "先看示例", sampleIcon, "", size, quiet, func() { p.selectTab(sampleTab) })
					iconActionButton(c, pal, "foot-notes", "写笔记", noteEditIcon, "", size, quiet, func() { p.closeSetup(); p.setMode(len(p.modes)) })
				}
				ui.Spacer(c)
				a := iconActionButton(c, pal, "foot-primary", action, nil, primaryKbd, size, primaryStyle, run)
				if s.focus && s.tab != apiTab {
					s.focus = false
					a.Focus()
				}
			})
		}
	})
}

func (p *Panel) setupHeading(c *ui.Context, pal *design.Palette, compact bool) {
	s := p.setup
	if compact && s.tab < permissionsTab {
		return
	}
	title := "接入模型"
	if p.cfg.Model != nil {
		title = "模型设置"
	}
	switch s.tab {
	case permissionsTab:
		title = "选区与截图权限"
	case successTab:
		title = "已连接"
	case sampleTab:
		title = "翻译示例"
	}
	ui.Row(c.Key("setup-heading")).FillWidth().AlignItems(ui.Center).Gap(10).Wrap().Children(func() {
		if s.tab == successTab {
			ui.Box(c).Size(24, 24).Radius(12).Background(pal.SuccessFill()).Center().Shrink(0).Children(func() {
				ui.Icon(c, checkCircleIcon).Size(15, 15).TextColor(pal.Success())
			})
		}
		ui.Text(c, title).FontWeight(700).FontSize(p.sz.Body * 1.32).TextColor(pal.Bright)
		if s.tab == sampleTab {
			statusBadge(c, pal, ui.Transparent, pal.Well(), pal.BorderSoft(), pal.Muted, "", "未联网", p.sz.Caption)
		}
		if s.tab == successTab && p.cfg.Model != nil {
			statusBadge(c, pal, ui.Transparent, pal.SuccessFill(), pal.Success().Alpha(0.32), pal.Success(), p.cfg.Model.Model, "", p.sz.Caption)
		}
		ui.Spacer(c)
		if s.tab < permissionsTab {
			if m := p.cfg.Model; m != nil {
				dot, fill, border, col, state := pal.Faint, pal.Card(), pal.BorderSoft(), pal.Muted, "正在检查连接…"
				switch {
				case m.Auth != config.AuthNone && m.APIKey == "":
					dot, fill, border, col, state = pal.DangerText(), pal.DangerFill(), pal.DangerBorder(), pal.DangerText(), "缺少 API Key"
				case p.connection.Err != nil:
					dot, fill, border, col, state = pal.DangerText(), pal.DangerFill(), pal.DangerBorder(), pal.DangerText(), connectionProblem(p.connection.Err)
				case p.connection.Known:
					dot, fill, border, col, state = pal.Success(), pal.SuccessFill(), pal.Success().Alpha(0.32), pal.Success(), "已连接"
				}
				statusBadge(c, pal, dot, fill, border, col, m.Model, state, p.sz.Caption)
			}
		}
	})
}

func (p *Panel) sampleView(c *ui.Context, pal *design.Palette) {
	ui.Column(c.Key("sample-card")).FillWidth().Background(pal.Card()).Border(1, pal.Border).Radius(10).Clip().Children(func() {
		ui.Column(c).FillWidth().Background(pal.Field()).Padding(14, 16).Gap(5).Children(func() {
			ui.Text(c, "原文 · English").FontSize(p.sz.Caption).FontWeight(600).TextColor(pal.Faint)
			ui.Text(c, "Keep a little room for the unexpected.").FontSize(p.sz.Source).TextColor(pal.Text).LineHeight(1.45)
		})
		ui.Divider(c).Background(pal.Border)
		ui.Column(c).FillWidth().Padding(14, 16).Gap(5).Children(func() {
			ui.Text(c, "译文 · 简体中文").FontSize(p.sz.Caption).FontWeight(600).TextColor(pal.Accent)
			ui.Text(c, "给意外留一点余地。").FontSize(p.sz.Source * 1.18).FontWeight(600).TextColor(pal.Bright).LineHeight(1.45)
		})
	})
	ui.Text(c, "这是内置示例。接入模型后，输入自己的文字，按 ⏎ 翻译。").FontSize(p.sz.Label).TextColor(pal.Muted).LineHeight(1.45)
}

func (p *Panel) connectedView(c *ui.Context, pal *design.Palette, compact bool) {
	if p.connection.Reply != "" {
		ui.Column(c.Key("connected-preview")).FillWidth().Background(pal.Card()).Border(1, pal.Success().Alpha(0.32)).Radius(10).Padding(12, 14).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "首次测试译文").FontSize(p.sz.Caption).FontWeight(600).TextColor(pal.Success())
				ui.Spacer(c)
				monoBadge(c, pal, fmt.Sprintf("%d ms", p.connection.Took.Milliseconds()), p.sz.Caption)
			})
			ui.Row(c).FillWidth().Background(pal.Field()).Border(1, pal.BorderSoft()).Radius(7).Padding(9, 12).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "hello").Font(design.CodeFamily).FontSize(p.sz.Body).TextColor(pal.Muted)
				ui.Text(c, "→").FontSize(p.sz.Body).FontWeight(700).TextColor(pal.Accent)
				ui.Text(c, p.connection.Reply).FontSize(p.sz.Source).FontWeight(600).TextColor(pal.Bright).Grow(1)
			})
		})
	}
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, "输入或粘贴文字即可使用。选区和截图权限可按需开启。").FontSize(p.sz.Label).TextColor(pal.Muted).LineHeight(1.45)
		p.permissionsView(c, pal, compact)
	})
}

func (p *Panel) agentView(c *ui.Context, pal *design.Palette, compact bool) {
	s := p.setup
	size := p.sz.Label
	ui.Column(c.Key("agent-card")).FillWidth().Background(pal.Card()).Border(1, pal.Border).Radius(10).Padding(14, 16).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(10).Children(func() {
			if !compact {
				ui.Box(c).Size(32, 32).Radius(8).Background(pal.Chosen()).Center().Shrink(0).Children(func() {
					ui.Icon(c, agentIcon).Size(16, 16).TextColor(pal.Accent)
				})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Text(c, "交给 Coding Agent 配置").FontSize(p.sz.Body).FontWeight(600).TextColor(pal.Bright)
				ui.Text(c, "把配置提示词粘贴给 Claude Code 或 Codex，改好后 Kami 会自动检测。").FontSize(size).TextColor(pal.Muted).LineHeight(1.45)
			})
		})

		if s.copied {
			ui.Row(c).Background(pal.SuccessFill()).Border(1, pal.Success().Alpha(0.32)).Radius(7).Padding(7, 10).Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, checkCircleIcon).Size(14, 14).TextColor(pal.Success())
				ui.Text(c, "已复制，可粘贴给 Agent").FontSize(size).FontWeight(600).TextColor(pal.Success())
			})
		}

		// Config file location bar with Finder reveal action.
		ui.Row(c.Key("agent-path")).FillWidth().Background(pal.Field()).Border(1, pal.BorderSoft()).Radius(8).Padding(6, 8, 6, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			if !compact {
				ui.Icon(c, fileIcon).Size(14, 14).TextColor(pal.Faint)
			}
			ui.Text(c, s.path).Font(design.CodeFamily).FontSize(p.sz.Caption).TextColor(pal.Muted).Grow(1).MinWidth(0).Selectable()
			var fldIcon *ui.SVG
			if !compact {
				fldIcon = folderIcon
			}
			iconActionButton(c, pal, "reveal-finder", "在 Finder 显示", fldIcon, "", size, outline, func() {
				if p.deps.RevealConfig != nil {
					p.deps.RevealConfig(s.path)
				}
			})
		})

		// Prompt preview toggle and expanded viewport.
		ui.Row(c.Key("agent-prompt-head")).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "配置提示词").FontSize(p.sz.Caption).FontWeight(600).TextColor(pal.Muted)
			ui.Spacer(c)
			label, chev := "查看全文", chevronRightIcon
			if s.expanded {
				label, chev = "收起", chevronDownIcon
			}
			iconActionButton(c, pal, "toggle-prompt-"+label, label, chev, "", size, selected(s.expanded), func() { s.expanded = !s.expanded })
		})
		if s.expanded {
			ui.Box(c.Key("agent-prompt-body")).FillWidth().Background(pal.Field()).Border(1, pal.BorderSoft()).Radius(8).Padding(11, 13).Children(func() {
				ui.Text(c, p.agentPrompt()).FontSize(size).TextColor(pal.Text).LineHeight(1.5).Selectable()
			})
		}
	})
}

func permissionIcon(id string) *ui.SVG {
	switch id {
	case operator.PermAccessibility:
		return accessibilityIcon
	case operator.PermInputMonitoring:
		return keyboardIcon
	case operator.PermScreenRecording:
		return cropIcon
	default:
		return shieldIcon
	}
}

func (p *Panel) permissionsView(c *ui.Context, pal *design.Palette, compact bool) {
	s := p.setup
	uses := map[string][]string{}
	for _, e := range operator.Entries(p.cfg) {
		for _, id := range e.Needs {
			uses[id] = append(uses[id], e.Shortcut.Glyphs())
		}
	}
	restart := false
	ui.Column(c.Key("perm-list")).FillWidth().Gap(7).Children(func() {
		for _, perm := range s.perms {
			used := strings.Join(uses[perm.ID], "、")
			if used == "" {
				used = "未绑定快捷键"
			}
			asked := p.deps.Asked != nil && p.deps.Asked(perm.ID)
			if perm.Restart || asked && !perm.Granted && perm.ID != operator.PermAccessibility {
				restart = true
			}
			cardBorder := pal.BorderSoft()
			iconBg, iconCol := pal.Well(), pal.Muted
			if perm.Granted && !perm.Restart {
				cardBorder = pal.Success().Alpha(0.32)
				iconBg, iconCol = pal.SuccessFill(), pal.Success()
			}
			ui.Row(c.Key(perm.ID)).FillWidth().Background(pal.Card()).Border(1, cardBorder).Radius(9).Padding(10, 13).Gap(11).AlignItems(ui.Center).Children(func() {
				if !compact {
					ui.Box(c).Size(32, 32).Radius(8).Background(iconBg).Center().Shrink(0).Children(func() {
						ui.Icon(c, permissionIcon(perm.ID)).Size(16, 16).TextColor(iconCol)
					})
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(7).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Text(c, perm.Name).FontSize(p.sz.Body).FontWeight(600).TextColor(pal.Bright)
						setupKeycap(c, pal, used, p.sz.Caption)
					})
					ui.Text(c, perm.Purpose).FontSize(p.sz.Label).TextColor(pal.Muted)
				})
				if perm.Granted {
					if perm.Restart {
						statusBadge(c, pal, pal.Warning(), pal.WarningFill(), pal.Warning().Alpha(0.32), pal.Warning(), "", "重启后可用", p.sz.Caption)
					} else {
						ui.Row(c).Background(pal.SuccessFill()).Border(1, pal.Success().Alpha(0.32)).Radius(6).Padding(4, 9).Gap(5).AlignItems(ui.Center).Shrink(0).Children(func() {
							ui.Icon(c, checkCircleIcon).Size(13, 13).TextColor(pal.Success())
							ui.Text(c, "已开启").FontSize(p.sz.Label).FontWeight(600).TextColor(pal.Success())
						})
					}
				} else {
					name := "授权"
					if asked {
						name = "打开设置"
					}
					iconActionButton(c, pal, "perm-btn-"+perm.ID, name, nil, "", p.sz.Label, chosen, func() {
						if p.deps.RequestPermission != nil {
							p.heldOpen = true
							p.applyLevel()
							p.deps.RequestPermission(perm.ID)
							p.refreshPermissions()
						}
					}).Label(name + perm.Name)
				}
			})
		}
	})

	if restart {
		ui.Row(c.Key("perm-restart")).FillWidth().Background(pal.WarningFill()).Border(1, pal.Warning().Alpha(0.32)).Radius(9).Padding(9, 12).Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
			if !compact {
				ui.Icon(c, alertIcon).Size(15, 15).TextColor(pal.Warning())
			}
			ui.Text(c, "若开关已打开，请重启 Kami。仍无效时移除后重新添加。").FontSize(p.sz.Label).TextColor(pal.Text).Grow(1).MinWidth(160)
			ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
				iconActionButton(c, pal, "perm-recheck", "重新检查权限", retryIcon, "", p.sz.Label, quiet, p.refreshPermissions)
				iconActionButton(c, pal, "perm-relaunch", "重新启动", nil, "", p.sz.Label, outline, p.Relaunch)
			})
		})
	} else {
		ui.Row(c.Key("perm-actions")).FillWidth().AlignItems(ui.Center).Children(func() {
			iconActionButton(c, pal, "perm-recheck", "重新检查权限", retryIcon, "", p.sz.Label, quiet, p.refreshPermissions)
		})
	}
}

func (p *Panel) modelForm(c *ui.Context, pal *design.Palette, compact bool) {
	s := p.setup
	w, _ := c.Size()
	m := &s.draft
	label := p.sz.Label
	captionSize := p.sz.Caption
	inputH := max(float32(34), p.sz.Body*1.55+10)
	cardPadY, cardPadX := float32(13), float32(16)
	cardGap := float32(11)
	if compact {
		cardPadY, cardPadX = 8, 10
		cardGap = 6
	}

	field := func(key, hint string, v *string, password, mono bool, aux func()) {
		ui.Column(c.Key("field-" + key)).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, key).FontSize(label).FontWeight(600).TextColor(pal.Text)
				ui.Spacer(c)
				if aux != nil {
					aux()
				}
			})
			input := ui.TextInputBase(c.Key(key), v).FillWidth().MinWidth(10).Height(inputH).
				Background(pal.Field()).PaddingX(11).Radius(7).Border(1, pal.Border).
				Label(key).Placeholder(hint).FontSize(p.sz.Body).TextColor(pal.Bright).
				Disabled(s.saving).OnChange(func() {
				s.invalidate()
				if key == "服务地址" {
					s.savedEndpoint = ""
					s.choices = nil
					m.APIKey = ""
				}
			}).OnSubmit(p.testModel)
			if mono && *v != "" {
				input.Font(design.CodeFamily)
			}
			if password {
				input.Password()
			}
			if input.Focused() {
				input.BorderColor(pal.Accent)
				input.DrawOver(func(pt *ui.Painter, r ui.Rect) {
					pt.Stroke(ui.Rect{X: r.X - 1.5, Y: r.Y - 1.5, W: r.W + 3, H: r.H + 3}, pal.Accent.Alpha(0.22), 8.5, 2)
				})
			}
			if s.focus && s.tab == apiTab {
				s.focus = false
				input.Focus()
			}
		})
	}

	renderChoices := func() {
		if len(s.choices) == 0 {
			return
		}
		ui.Box(c.Key("choices-frame")).FillWidth().Background(pal.Field()).Border(1, pal.BorderSoft()).Radius(8).Padding(4).Children(func() {
			ui.Scroll(c.Key("available")).MaxHeight(148).Shrink(0).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					for i, choice := range s.choices {
						active := m.Model == choice.ID && m.Endpoint == choice.Endpoint
						rowLabel := choice.Source + "   ·   " + choice.ID
						row := ui.Row(c.Key(fmt.Sprintf("choice-%d-%s", i, choice.ID))).Focusable().Label(rowLabel).
							FillWidth().Radius(6).Padding(7, 10).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
							OnClick(func() { s.choose(choice) }).
							OnShortcut(0, ui.KeyEnter, func() { s.choose(choice) }).
							OnShortcut(0, ui.KeySpace, func() { s.choose(choice) })
						switch {
						case active:
							row.Background(pal.Chosen()).Border(1, pal.Accent.Alpha(0.4))
						case row.Hovered():
							row.Background(pal.Hover()).Border(1, ui.Transparent)
						default:
							row.Border(1, ui.Transparent)
						}
						if row.FocusVisible() {
							row.Border(1, pal.Accent)
						}
						row.Children(func() {
							if active {
								ui.Icon(c, checkCircleIcon).Size(14, 14).TextColor(pal.Accent)
							} else {
								ui.Box(c).Size(13, 13).Radius(6.5).Border(1.3, pal.Border).Shrink(0)
							}
							ui.Box(c).Background(pal.Well()).Border(1, pal.BorderSoft()).Radius(5).Padding(1.5, 6).Shrink(0).Children(func() {
								ui.Text(c, choice.Source).FontSize(captionSize).FontWeight(600).TextColor(pal.Muted)
							})
							t := ui.Text(c, choice.ID).Font(design.CodeFamily).FontSize(label).TextColor(pal.Bright).Grow(1).MinWidth(0).MaxLines(1)
							if active {
								t.FontWeight(600)
							}
							if host := endpointHost(choice.Endpoint); host != "" && !compact {
								ui.Text(c, host).Font(design.CodeFamily).FontSize(captionSize).TextColor(pal.Muted).Shrink(0)
							}
						})
					}
				})
			})
		})
	}

	// Main configuration card.
	ui.Column(c.Key("model-card")).FillWidth().Background(pal.Card()).Border(1, pal.Border).Radius(10).Padding(cardPadY, cardPadX).Gap(cardGap).Children(func() {
		switch s.tab {
		case apiTab:
			// Level-2 provider selection: distinct bordered tiles inside the card.
			ui.Column(c.Key("provider-section")).FillWidth().Gap(7).Children(func() {
				if !compact {
					ui.Text(c, "服务商").FontSize(captionSize).FontWeight(600).TextColor(pal.Muted)
				}
				ui.Row(c.Key("providers")).Wrap().Gap(func() float32 {
					if compact {
						return 4
					}
					return 6
				}()).Children(func() {
					for i, provider := range config.Providers {
						on := s.provider == i
						dx, dy := float32(10), float32(5.5)
						if compact {
							dx, dy = 6, 3
						}
						tile := ui.Row(c.Key("prov-"+provider.Name)).Focusable().Label(provider.Name).
							Radius(7).Padding(dy, dx).Gap(6).AlignItems(ui.Center).Shrink(0).Cursor(ui.CursorPointer).
							OnClick(func() {
								if !s.saving {
									s.preset(i)
								}
							}).OnShortcut(0, ui.KeyEnter, func() {
							if !s.saving {
								s.preset(i)
							}
						}).OnShortcut(0, ui.KeySpace, func() {
							if !s.saving {
								s.preset(i)
							}
						})
						textCol := pal.Text
						switch {
						case on:
							tile.Background(pal.Chosen()).Border(1, pal.Accent.Alpha(0.55))
							textCol = pal.Accent
						case tile.Hovered():
							tile.Background(pal.Field()).Border(1, pal.Border)
							textCol = pal.Bright
						default:
							tile.Background(pal.Field()).Border(1, pal.BorderSoft())
						}
						if tile.FocusVisible() {
							tile.Border(1, pal.Accent)
						}
						tile.Children(func() {
							if on {
								statusDot(c, pal.Accent)
							}
							t := ui.Text(c, provider.Name).FontSize(label).TextColor(textCol)
							if on {
								t.FontWeight(600)
							}
						})
					}
				})
			})
			ui.Divider(c).Background(pal.BorderSoft())

		case localTab:
			ui.Row(c.Key("local-head")).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
				ui.Text(c, "本机模型服务").FontSize(p.sz.Body).FontWeight(600).TextColor(pal.Bright)
				if len(s.choices) > 0 {
					statusBadge(c, pal, pal.Success(), pal.SuccessFill(), pal.Success().Alpha(0.3), pal.Success(), "", fmt.Sprintf("发现 %d 个", len(s.choices)), captionSize)
				}
				ui.Spacer(c)
				if s.draft.Endpoint != "" || len(s.choices) > 0 || s.details {
					iconActionButton(c, pal, "local-refresh", "重新查找", retryIcon, "", label, quiet, p.discover)
				}
				toggle := "手动填写"
				if s.details {
					toggle = "收起详情"
				}
				iconActionButton(c, pal, "local-details-"+toggle, toggle, slidersIcon, "", label, selected(s.details), func() { s.details = !s.details })
			})
			ui.Text(c, "启动 Ollama，或在 LM Studio 的 Developer 中启动服务并加载模型。").FontSize(label).TextColor(pal.Muted).LineHeight(1.45)
			renderChoices()
			if len(s.choices) == 0 && s.cancel == nil && !s.details && m.Endpoint == "" {
				ui.Row(c).FillWidth().Background(pal.Field()).Border(1, pal.BorderSoft()).Radius(8).Padding(12, 14).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, localIcon).Size(16, 16).TextColor(pal.Faint)
					ui.Text(c, "未检测到正在运行的本机模型，可启动服务后重新查找，或手动填写服务地址。").FontSize(label).TextColor(pal.Muted).Grow(1)
				})
			}

		case subscriptionTab:
			ui.Row(c.Key("sub-head")).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
				if !compact {
					ui.Box(c).Size(28, 28).Radius(7).Background(pal.Well()).Center().Shrink(0).Children(func() {
						ui.Icon(c, gatewayIcon).Size(14, 14).TextColor(pal.Accent)
					})
				}
				ui.Text(c, "已有订阅与本机网关").FontSize(p.sz.Body).FontWeight(600).TextColor(pal.Bright)
				ui.Spacer(c)
				if s.draft.Endpoint != "" || len(s.choices) > 0 || s.details {
					iconActionButton(c, pal, "sub-refresh", "重新查找", retryIcon, "", label, quiet, p.discover)
				}
				toggle := "手动填写"
				if s.details {
					toggle = "收起详情"
				}
				iconActionButton(c, pal, "sub-details-"+toggle, toggle, slidersIcon, "", label, selected(s.details), func() { s.details = !s.details })
			})
			ui.Text(c, "ChatGPT 和 Claude 订阅通常不含 API 额度。可使用单独付费的 API，或你有权使用的本机网关。").FontSize(label).TextColor(pal.Text).LineHeight(1.5)
			ui.Row(c).FillWidth().Background(pal.Field()).Border(1, pal.BorderSoft()).Radius(8).Padding(9, 12).Gap(9).AlignItems(ui.Center).Wrap().Children(func() {
				monoBadge(c, pal, "127.0.0.1:3425", captionSize)
				ui.Text(c, "仅检查本机 magpie 端口 3425。网关要保持运行，使用前请确认服务条款与额度。").FontSize(label).TextColor(pal.Muted).Grow(1).MinWidth(180).LineHeight(1.45)
			})
			renderChoices()
		}

		// Level-3 connection details: cleanly separated endpoint mode, URL preview, protocol, and auth.
		if s.details {
			if s.tab != apiTab {
				ui.Divider(c).Background(pal.BorderSoft())
			}
			field("服务地址", "https://example.com/v1 或完整请求地址", &m.Endpoint, false, true, func() {
				segmentedControl(c, pal, "address-type", []segItem{
					{key: "addr-base", label: "基础地址", on: s.base, click: func() { s.invalidate(); s.savedEndpoint = ""; s.base = true }},
					{key: "addr-full", label: "完整地址", on: !s.base, click: func() { s.invalidate(); s.base = false }},
				}, captionSize, pal.Well(), false, compact)
			})
			if m.Endpoint != "" {
				resolved := llm.SafeEndpoint(config.Endpoint(m.Endpoint, m.Format, s.base))
				ui.Row(c.Key("endpoint-preview")).FillWidth().Background(pal.Well()).Border(1, pal.BorderSoft()).Radius(7).Padding(6, 10).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Background(pal.Chosen()).Radius(4).Padding(1.5, 5).Shrink(0).Children(func() {
						ui.Text(c, "POST").Font(design.CodeFamily).FontSize(max(captionSize-1, 9.5)).FontWeight(700).TextColor(pal.Accent)
					})
					ui.Text(c, "请求将发送到").FontSize(captionSize).TextColor(pal.Muted).Shrink(0)
					ui.Text(c, resolved).Font(design.CodeFamily).FontSize(captionSize).TextColor(pal.Text).Grow(1).MinWidth(0)
				})
			}

			// Protocol and auth segmented groups: side-by-side on wide panels, stacked when narrow.
			formatItems := []segItem{
				{key: "fmt-chat", label: "Chat Completions", on: m.Format == config.FormatChatCompletions, click: func() {
					s.invalidate()
					m.Format = config.FormatChatCompletions
					m.Auth = config.FormatChatCompletions.DefaultAuth()
					m.APIKey = ""
				}},
				{key: "fmt-resp", label: "Responses", on: m.Format == config.FormatResponses, click: func() {
					s.invalidate()
					m.Format = config.FormatResponses
					m.Auth = config.FormatResponses.DefaultAuth()
					m.APIKey = ""
				}},
				{key: "fmt-msg", label: "Messages", on: m.Format == config.FormatAnthropicMessages, click: func() {
					s.invalidate()
					m.Format = config.FormatAnthropicMessages
					m.Auth = config.FormatAnthropicMessages.DefaultAuth()
					m.APIKey = ""
				}},
			}
			authItems := []segItem{
				{key: "auth-bearer", label: "Bearer", on: m.Auth == config.AuthBearer, click: func() { s.invalidate(); m.Auth = config.AuthBearer; m.APIKey = "" }},
				{key: "auth-xapi", label: "x-api-key", on: m.Auth == config.AuthXAPIKey, click: func() { s.invalidate(); m.Auth = config.AuthXAPIKey; m.APIKey = "" }},
				{key: "auth-api", label: "api-key", on: m.Auth == config.AuthAPIKey, click: func() { s.invalidate(); m.Auth = config.AuthAPIKey; m.APIKey = "" }},
				{key: "auth-none", label: "无需认证", on: m.Auth == config.AuthNone, click: func() { s.invalidate(); m.Auth = config.AuthNone; m.APIKey = "" }},
			}
			segBlock := func(rowKey, title string, items []segItem) {
				ui.Column(c.Key(rowKey)).Gap(4).Children(func() {
					ui.Text(c, title).FontSize(captionSize).FontWeight(600).TextColor(pal.Muted)
					segmentedControl(c, pal, rowKey+"-seg", items, captionSize, pal.Well(), false, compact)
				})
			}
			if w >= 680 {
				ui.Row(c.Key("protocol-auth-grid")).FillWidth().Gap(16).AlignItems(ui.Start).Wrap().Children(func() {
					segBlock("format-row", "协议格式", formatItems)
					segBlock("auth-row", "认证方式", authItems)
				})
			} else {
				segBlock("format-row", "协议格式", formatItems)
				segBlock("auth-row", "认证方式", authItems)
			}
			ui.Divider(c).Background(pal.BorderSoft())
		}

		// Primary credential and model inputs.
		if s.tab == apiTab || s.details || m.Endpoint != "" {
			pr := config.Providers[s.provider]
			renderKey := func() {
				hint := "粘贴密钥，仅保存在本机 config.json"
				if current := p.cfg.Model; current != nil && current.APIKey != "" && current.Endpoint == s.endpoint() && current.Auth == m.Auth && current.Format == m.Format {
					hint = "已保存，留空继续使用"
				}
				if compact && strings.HasPrefix(hint, "粘贴") {
					hint = "粘贴密钥，仅存本机"
				}
				var keyAux func()
				if s.tab == apiTab && pr.Keys != "" {
					keyAux = func() {
						btn := ui.Row(c.Key("get-key")).Focusable().Label("获取密钥 ↗").Radius(5).Padding(2, 6).Gap(3).AlignItems(ui.Center).Cursor(ui.CursorPointer).
							OnClick(func() {
								if p.openURL != nil {
									p.openURL(pr.Keys)
								}
							})
						col := pal.Accent
						if btn.Hovered() {
							btn.Background(pal.Chosen())
						}
						if btn.FocusVisible() {
							btn.Border(1, pal.Accent)
						}
						btn.Children(func() {
							ui.Text(c, "获取密钥").FontSize(captionSize).FontWeight(500).TextColor(col)
							ui.Icon(c, externalIcon).Size(11, 11).TextColor(col)
						})
					}
				}
				field("API Key", hint, &m.APIKey, true, false, keyAux)
			}
			renderModel := func() {
				var modelAux func()
				if s.tab == apiTab && pr.Keys != "" {
					modelAux = func() {
						btn := ui.Row(c.Key("fetch-models")).Focusable().Label("获取模型列表").Radius(5).Padding(2, 6).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer).
							OnClick(p.discover).OnShortcut(0, ui.KeyEnter, p.discover).OnShortcut(0, ui.KeySpace, p.discover)
						col := pal.Muted
						if btn.Hovered() {
							btn.Background(pal.Hover())
							col = pal.Bright
						}
						if btn.FocusVisible() {
							btn.Border(1, pal.Accent)
						}
						btn.Children(func() {
							ui.Icon(c, retryIcon).Size(11, 11).TextColor(col)
							ui.Text(c, "获取模型列表").FontSize(captionSize).TextColor(col)
						})
					}
				}
				field("模型 ID", "填写服务商提供的模型名称", &m.Model, false, true, modelAux)
			}

			if s.details && !compact && w >= 640 && m.Auth != config.AuthNone {
				ui.Row(c.Key("cred-model-row")).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
					ui.Box(c).Grow(3).MinWidth(0).Children(renderKey)
					ui.Box(c).Grow(2).MinWidth(0).Children(renderModel)
				})
			} else {
				if m.Auth != config.AuthNone {
					renderKey()
				}
				renderModel()
			}

			if s.tab == apiTab {
				renderChoices()
			}
		}

		// Card footer: details toggle and billing/test notice (pinned in the
		// compact footer so narrow windows keep both visible above the fold).
		if !compact && (s.tab == apiTab || s.draft.Endpoint != "") {
			ui.Divider(c).Background(pal.BorderSoft())
			ui.Row(c.Key("options")).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				if s.tab == apiTab {
					toggle, chev := "连接详情", chevronRightIcon
					if s.details {
						toggle, chev = "收起详情", chevronDownIcon
					}
					iconActionButton(c, pal, "toggle-details-"+toggle, toggle, chev, "", captionSize, quiet, func() { s.details = !s.details })
				}
				ui.Spacer(c)
				note := "测试会发送 hello，可能计费。"
				if p.cfg.Model != nil {
					note = "测试发送 hello，可能计费。通过后替换当前模型，请保管好原密钥。"
				}
				ui.Text(c, note).TextColor(pal.Muted).FontSize(captionSize).LineHeight(1.4)
			})
		}
	})
}
