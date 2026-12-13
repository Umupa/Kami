// Package design holds the design tokens of every window: the themes,
// Omarchy's and Flexoki's (flexoki-night by default), system type, flat shapes with
// hairline borders and no shadows, and the measures and motion of the chat,
// after monocode's. Views take colors from a Palette and sizes from the
// constants here, never literals of their own.
package design

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Palette is the set of colors of one theme.
type Palette struct {
	Dark bool

	Background ui.Color // the panel
	Surface    ui.Color // code blocks, table headers, chips
	Raised     ui.Color // the chosen row, the active tab
	Border     ui.Color // hairlines between parts, around blocks
	Edge       ui.Color // the panel's frame, tinted by the accent

	Text   ui.Color // body text
	Bright ui.Color // strong text, the source
	Muted  ui.Color // meta lines, descriptions
	Faint  ui.Color // placeholders, key hints

	Accent     ui.Color // the run key, headings, the active mode
	AccentText ui.Color // text on Accent
	Link       ui.Color
	Code       ui.Color // code spans
	Quote      ui.Color // the bar along quotes

	// Operator colors operator mode: its command, its pill and its sparkles.
	Operator     ui.Color
	OperatorFill ui.Color
	Sparkle      ui.Color
	Danger       ui.Color

	// Syntax colors code by kind of token.
	Keyword, String, Number, Comment, Function, Type ui.Color
}

// Chosen is the fill of the chosen item of a list or a row of tabs: a tint
// of the accent, so that it reads on every theme.
func (p *Palette) Chosen() ui.Color { return p.Accent.Alpha(0.14) }

// Hover is the fill of an item under the pointer.
func (p *Palette) Hover() ui.Color { return p.Raised.Alpha(0.6) }

// Card is a soft grouped container surface that steps gently away from
// Background across all light and dark themes.
func (p *Palette) Card() ui.Color {
	if p.Dark {
		return p.Background.Mix(p.Text, 0.048)
	}
	return p.Background.Mix(p.Text, 0.032)
}

// Track is the outer track for a segmented control placed directly on Background.
func (p *Palette) Track() ui.Color {
	return p.Background.Mix(p.Text, 0.055)
}

// Well is a recessed tray for inset segmented controls, keycaps, and previews.
func (p *Palette) Well() ui.Color {
	if p.Dark {
		return p.Background.Mix(p.Text, 0.024)
	}
	return p.Background.Mix(p.Text, 0.062)
}

// Field is the surface of an editable input or crisp inner sheet inside a Card.
func (p *Palette) Field() ui.Color {
	if p.Dark {
		return p.Background.Mix(p.Text, 0.018)
	}
	return p.Background
}

// SegmentActive is the lifted thumb of a segmented control.
func (p *Palette) SegmentActive() ui.Color {
	if p.Dark {
		return p.Background.Mix(p.Text, 0.13)
	}
	return p.Background
}

// BorderSoft is a subtle hairline used for inner separators and quiet frames.
func (p *Palette) BorderSoft() ui.Color { return p.Background.Mix(p.Text, 0.09) }

// composite blends a possibly translucent color over an opaque surface.
func composite(fg, bg ui.Color) ui.Color {
	if fg.A == 255 {
		return fg
	}
	return bg.Mix(ui.Color{R: fg.R, G: fg.G, B: fg.B, A: 255}, float32(fg.A)/255)
}

// readableOn shifts fg toward target by the smallest amount needed to reach
// minContrast against every opaque surface.
func readableOn(fg, target ui.Color, minContrast float64, surfaces ...ui.Color) ui.Color {
	fits := func(c ui.Color) bool {
		for _, bg := range surfaces {
			if Contrast(c, bg) < minContrast {
				return false
			}
		}
		return true
	}
	if fits(fg) {
		return fg
	}
	lo, hi := float32(0), float32(1)
	for range 12 {
		mid := (lo + hi) / 2
		if fits(fg.Mix(target, mid)) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return fg.Mix(target, hi)
}

func (p *Palette) inkPole() ui.Color {
	if p.Dark {
		return ui.Color{R: 255, G: 255, B: 255, A: 255}
	}
	return ui.Color{R: 0, G: 0, B: 0, A: 255}
}

// Placeholder returns a muted text color for input placeholders and secondary
// captions that stays distinct from typed text while preserving comfortable
// contrast against Field across every built-in theme.
func (p *Palette) Placeholder() ui.Color {
	return readableOn(p.Text.Mix(p.Background, 0.36), p.Text, 4.7, p.Background, p.Field(), p.Card())
}

// Semantic status roles derived from the theme palette, guaranteed to keep
// >= 4.7:1 WCAG contrast on Background, Card, and their own tinted fills.
func (p *Palette) SuccessFill() ui.Color { return p.Code.Alpha(0.14) }
func (p *Palette) Success() ui.Color {
	fillBg := composite(p.SuccessFill(), p.Background)
	fillCard := composite(p.SuccessFill(), p.Card())
	return readableOn(p.Code, p.inkPole(), 4.7, p.Background, p.Card(), fillBg, fillCard)
}

func (p *Palette) WarningFill() ui.Color { return p.Sparkle.Alpha(0.14) }
func (p *Palette) Warning() ui.Color {
	fillBg := composite(p.WarningFill(), p.Background)
	fillCard := composite(p.WarningFill(), p.Card())
	return readableOn(p.Sparkle, p.inkPole(), 4.7, p.Background, p.Card(), fillBg, fillCard)
}

func (p *Palette) DangerFill() ui.Color   { return p.Danger.Alpha(0.09) }
func (p *Palette) DangerBorder() ui.Color { return p.Danger.Alpha(0.30) }

// DangerText returns a readable foreground derived from Danger that meets WCAG
// AA contrast even on DangerFill and nested HTTP status pills.
func (p *Palette) DangerText() ui.Color {
	fillBg := composite(p.DangerFill(), p.Background)
	fillCard := composite(p.DangerFill(), p.Card())
	pillBg := composite(p.Danger.Alpha(0.15), fillBg)
	return readableOn(p.Danger, p.inkPole(), 4.7, p.Background, p.Card(), fillBg, fillCard, pillBg)
}

// Type sizes in points, and line heights as multiples of the size.
const (
	FontCaption = 11
	FontLabel   = 12
	FontBody    = 13.5
	FontSource  = 15

	LineHeightBody   = 1.65
	LineHeightSource = 1.5
)

// Radii in points: flat, barely rounded.
const (
	RadiusPanel = 12
	RadiusBlock = 8
	RadiusChip  = 6
)

// Spacing in points.
const (
	SpaceX       = 20
	SpaceSourceY = 16
	SpaceResultY = 18
	SpaceTurns   = 22
	ResultFade   = 10 // the fade along a result's edge that scrolling cuts
	JumpSize     = 26 // the round button back to the latest
)

// The panel (requirements F1.2, F1.3).
const (
	PanelWidth       = 800
	PanelTopRatio    = 0.2 // of the visible height, where the top edge sits
	PanelMaxRatio    = 0.7 // of the visible height, the tallest the panel grows
	PanelMaxHeight   = 720 // the tallest it grows on a large display, to read without travel
	SourceMaxRatio   = 0.3 // of the visible height, the tallest the source grows
	ControlBarHeight = 44
	FollowPadTop     = 11 // above the follow-up row
	FollowPadBottom  = 3  // under it: the control bar's own padding is the rest of the room
)

// Motion, after monocode's.
const (
	MotionWordFade   = 320 * time.Millisecond // each word as it streams in
	MotionCatchUp    = 400 * time.Millisecond
	MotionHeight     = 150 * time.Millisecond
	MotionCopiedHold = 1500 * time.Millisecond
	MotionThinking   = 1600 * time.Millisecond // the pulse while waiting
	// Operator mode: the sheen across its name as it turns on, and the
	// sparkles of a request sent in it.
	MotionSheen    = 900 * time.Millisecond
	MotionSparkles = 3200 * time.Millisecond
)

// UITheme turns a palette into the window theme, so that MyGo's own widgets
// (scroll bars, menus, text selection) take its colors and font too.
func UITheme(base ui.Theme, p *Palette, size float32) *ui.Theme {
	t := base
	t.Dark = p.Dark
	t.Background, t.Surface = p.Background, p.Surface
	t.SurfaceHover, t.SurfacePressed = p.Raised, p.Raised
	t.Border, t.Text, t.TextMuted = p.Border, p.Text, p.Placeholder()
	t.Accent, t.AccentHover, t.AccentPressed, t.AccentText = p.Accent, p.Accent, p.Accent, p.AccentText
	t.Danger = p.Danger
	t.Selection = p.Accent.Alpha(0.3)
	t.Focus = p.Accent
	t.Scrollbar = p.Faint.Alpha(0.5)
	t.Radius = RadiusChip
	t.Font, t.FontSize = FontFamily, size
	return &t
}
