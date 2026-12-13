package note

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func BenchmarkHighlight(b *testing.B) {
	body := strings.Repeat("## 新的 **item** `code` https://example.test\n- [x] __complete__ and 中文\n", 1500)
	for b.Loop() {
		if len(Highlight(body)) != 10500 {
			b.Fatal(len(Highlight(body)))
		}
	}
}
func corpus(n int) []Note {
	notes := make([]Note, n)
	for i := range notes {
		notes[i] = Note{Name: fmt.Sprintf("%05d.md", i), Text: fmt.Sprintf("# Title %d\n", i) + strings.Repeat("这是 Some English text and 中文 mixed.\n", 47) + fmt.Sprintf("结尾 Marker %d\n", i)}
	}
	return notes
}
func BenchmarkSearch(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		notes := corpus(n)
		for _, q := range []string{"", "absent", "marker 97", "结尾"} {
			b.Run(fmt.Sprintf("%d/%s", n, q), func(b *testing.B) {
				for b.Loop() {
					m := Search(notes, q)
					if (q == "absent") != (len(m) == 0) {
						b.Fatal(len(m))
					}
				}
			})
		}
	}
}
func BenchmarkRefresh(b *testing.B) {
	s := NewStore(b.TempDir(), nil)
	for _, n := range corpus(1000) {
		if err := os.WriteFile(filepath.Join(s.Dir, n.Name), []byte(n.Text), 0600); err != nil {
			b.Fatal(err)
		}
	}
	s.List()
	for b.Loop() {
		if out, err := s.List(); err != nil || len(out) != 1000 {
			b.Fatal(err, len(out))
		}
	}
}
