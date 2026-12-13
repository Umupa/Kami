package panel

import (
	"fmt"
	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/note"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func benchPanel(tb testing.TB) (*Panel, *ui.Tester) {
	tb.Helper()
	dir := tb.TempDir()
	path := filepath.Join(dir, config.FileName)
	if err := config.WriteFile(path, []byte(testConfig)); err != nil {
		tb.Fatal(err)
	}
	p := newPanel(Deps{Store: config.NewStore(path, nil), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), NotesDir: func(*config.Config) string { return dir }})
	p.place = placeOn(mygo.Rectangle{Width: 1440, Height: 875})
	p.after = func(time.Duration, func()) {}
	tt := ui.NewTester(p.view, 800, 600)
	tt.Frame()
	return p, tt
}
func TestFirstFrame(t *testing.T) {
	start := time.Now()
	benchPanel(t)
	t.Log("first-us", time.Since(start).Microseconds())
}
func BenchmarkStartup(b *testing.B) {
	for b.Loop() {
		benchPanel(b)
	}
}
func BenchmarkPanelFrame(b *testing.B) {
	p, tt := benchPanel(b)
	p.source = "Document with 例子"
	tt.Frame()
	for b.Loop() {
		tt.Frame()
	}
}
func BenchmarkTranslateTarget(b *testing.B) {
	p, _ := benchPanel(b)
	p.source = strings.Repeat("你好OK", 250000)
	for b.Loop() {
		if p.translateTarget() == "" {
			b.Fatal()
		}
	}
}
func BenchmarkNoteList(b *testing.B) {
	p, _ := benchPanel(b)
	for i := range 1000 {
		p.notes.all = append(p.notes.all, note.Note{Name: fmt.Sprint(i), Text: strings.Repeat("Title 中文 Foo\n", 130)})
	}
	p.notes.query = "absent"
	for b.Loop() {
		if rows, _ := p.listRows(); len(rows) != 0 {
			b.Fatal()
		}
	}
}
func BenchmarkNoteFrame(b *testing.B) {
	p, tt := benchPanel(b)
	p.modeIdx = len(p.modes)
	p.notes.loaded = true
	p.notes.cur = "sample.md"
	p.notes.text = strings.Repeat("## 新的 **item** `code` https://example.test\n- [x] __complete__ and 中文\n", 1500)
	p.notes.seen, p.notes.saved = p.notes.text, p.notes.text
	tt.Frame()
	for b.Loop() {
		tt.Frame()
	}
}
func BenchmarkNoteRanges(b *testing.B) {
	p, _ := benchPanel(b)
	body := strings.Repeat("## 新的 **item** `code` https://example.test\n- [x] __complete__ and 中文\n", 1500)
	for b.Loop() {
		if len(p.notes.editor.highlight(body, p.pal, 0, 80)) == 0 {
			b.Fatal()
		}
	}
}
func BenchmarkStreamAppend(b *testing.B) {
	for b.Loop() {
		reply := new(streamBuffer)
		for range 5120 {
			reply.append("test")
		}
		if len(reply.snapshot(false)) != 20480 {
			b.Fatal()
		}
	}
}
