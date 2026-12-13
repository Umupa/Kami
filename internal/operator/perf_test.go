package operator

import (
	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/design"
	"testing"
)

func BenchmarkOperatorSystem(b *testing.B) {
	raw := []byte(`{"version":1}`)
	c, _ := config.Decode(raw)
	s := State{Config: c, Palettes: map[string]map[string]string{}}
	for _, id := range config.Themes {
		s.Palettes[id] = design.For(id, false).Colors()
	}
	for b.Loop() {
		System(s)
	}
	b.ReportMetric(float64(len(System(s))), "bytes/prompt")
}
