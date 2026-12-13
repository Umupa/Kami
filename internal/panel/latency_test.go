//go:build perf

package panel

import (
	"github.com/Umupa/Kami/internal/session"
	"sort"
	"strings"
	"testing"
	"time"
)

func TestFrameSamples(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	for _, label := range []string{"empty", "long", "note", "paste", "lines"} {
		t.Run(label, func(t *testing.T) {
			p, tt := benchPanel(t)
			var elapsed []int
			var buf strings.Builder
			switch label {
			case "note":
				p.modeIdx = len(p.modes)
				p.notes.loaded = true
				p.notes.cur = "a.md"
				p.notes.text = strings.Repeat("## 新的 **item** `code` https://example.test\n- [x] __complete__ and 中文\n", 1500)
				p.notes.seen, p.notes.saved = p.notes.text, p.notes.text
			case "long":
				p.source = "Go"
				p.sess = session.New(p.modes[0], p.source)
			case "paste", "lines":
				text := strings.Repeat("例子A ", 250000)
				if label == "lines" {
					text = strings.Repeat("例子A\n", 250000)
				}
				before := time.Now()
				p.source = text
				tt.Frame()
				t.Log(label, "first-us", time.Since(before).Microseconds())
				return
			}
			tt.Frame()
			for range 600 {
				if label == "long" {
					buf.WriteString(strings.Repeat("Go中文", 24) + " end")
					p.sess.Last().Reply = buf.String()
				}
				tt.Advance(8 * time.Millisecond)
				start := time.Now()
				tt.Frame()
				elapsed = append(elapsed, int(time.Since(start).Microseconds()))
			}
			sort.Ints(elapsed)
			t.Log(label, "p50-us", elapsed[299], "p95-us", elapsed[569], "max-us", elapsed[599])
		})
	}
}
