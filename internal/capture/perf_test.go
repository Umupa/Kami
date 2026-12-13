package capture

import (
	"testing"

	"github.com/Umupa/Kami/internal/macos"
)

func BenchmarkCaptureLayout(b *testing.B) {
	lines := make([]macos.Line, 128)
	for i := range lines {
		lines[i] = macos.Line{
			Text: "The new storage engine keeps every write in an append-only log.",
			Box:  macos.Rect{Y: float64(i) / 128, W: .9, H: 1.0 / 160},
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		recognizedText(lines)
	}
}
