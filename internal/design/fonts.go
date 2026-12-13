package design

const FontFamily = "system-ui"
const CodeFamily = "monospace"

// Sizes are the type sizes for a body size: the others keep their ratio to
// it, so one setting scales the panel's text.
type Sizes struct {
	Caption, Label, Body, Source float32
}

// Font size limits, in points.
const (
	MinFontSize = 11
	MaxFontSize = 22
)

// SizesFor returns the sizes for a body size; zero is the default.
func SizesFor(body float32) Sizes {
	if body <= 0 {
		body = FontBody
	}
	body = max(MinFontSize, min(body, MaxFontSize))
	k := body / FontBody
	return Sizes{Caption: FontCaption * k, Label: FontLabel * k, Body: body, Source: FontSource * k}
}
