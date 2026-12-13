package note

import (
	"bytes"
	"image"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/tiff"
)

func TestIncrementalMarkup(t *testing.T) {
	var m Markup
	rng := rand.New(rand.NewPCG(6, 9))
	lines := []string{"# 甲", "```go", "x", "```", "- [x] 好 **粗**", "", "> abc", "__y__", "![a](b)", "https://example.test"}
	text := "a\n```\nb\n```\n"
	for i := 0; i < 2000; i++ {
		parts := strings.Split(text, "\n")
		j := rng.IntN(len(parts))
		line := lines[rng.IntN(len(lines))]
		switch rng.IntN(3) {
		case 0:
			parts = slices.Insert(parts, j, line)
		case 1:
			parts[j] = line
		case 2:
			parts = slices.Delete(parts, j, j+1)
		}
		text = strings.Join(parts, "\n")
		if got, want := m.Update(text), Highlight(text); !slices.Equal(got, want) {
			t.Fatalf("edit %d %q\ngot %v\nwant %v", i, text, got, want)
		}
	}
}

func TestRefreshReadsOnlyChangedFiles(t *testing.T) {
	s := NewStore(t.TempDir(), nil)
	for _, name := range []string{"a.md", "b.md"} {
		if _, err := s.Write(name, "one"); err != nil {
			t.Fatal(err)
		}
	}
	s.List()
	s.List()
	if s.reads != 2 {
		t.Fatal(s.reads)
	}
	path := filepath.Join(s.Dir, "a.md")
	st, _ := os.Stat(path)
	if _, err := s.Write("a.md", "two"); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(path, st.ModTime(), st.ModTime())
	s.List()
	if s.reads != 3 {
		t.Fatal(s.reads)
	}
	if _, err := s.Save("a.md", "new", "one", true); err != ErrConflict {
		t.Fatal(err)
	}
}

func TestClipboardTIFF(t *testing.T) {
	var b bytes.Buffer
	if err := tiff.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 25)), nil); err != nil {
		t.Fatal(err)
	}
	out, err := ClipboardPNG(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if cfg, err := png.DecodeConfig(bytes.NewReader(out)); err != nil || cfg.Width != 40 || cfg.Height != 25 {
		t.Fatal(cfg, err)
	}
}

func BenchmarkEditLine(b *testing.B) {
	var m Markup
	body := strings.Repeat("## 新的 **item** `code` https://example.test\n- [x] __complete__ and 中文\n", 750)
	input := [2]string{body + "**first**\n" + body, body + "**第一**\n" + body}
	m.Update(input[0])
	i := 0
	for b.Loop() {
		i = 1 - i
		if len(m.Update(input[i])) != 10501 {
			b.Fatal("lost spans")
		}
	}
}
