package design

import (
	"math"
	"testing"
)

func TestTableWidthsKeepNaturalWidthWhenItFits(t *testing.T) {
	want := []float32{80, 240, 140}
	got := tableWidths(want, []float32{80, 100, 80}, 600)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("column %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestTableWidthsShareAvailableWidth(t *testing.T) {
	want := []float32{80, 420, 260}
	minWidth := []float32{80, 110, 110}
	got := tableWidths(want, minWidth, 500)
	total := float32(0)
	for i := range got {
		total += got[i]
		if got[i] < minWidth[i] || got[i] > want[i] {
			t.Errorf("column %d = %v, outside [%v, %v]", i, got[i], minWidth[i], want[i])
		}
	}
	if math.Abs(float64(total-500)) > 0.01 {
		t.Errorf("total width = %v, want 500", total)
	}
	if got[0] != want[0] {
		t.Errorf("short column = %v, want natural width %v", got[0], want[0])
	}
}

func TestTableWidthsKeepMinimumsForScrolling(t *testing.T) {
	want := []float32{80, 240, 220}
	minWidth := []float32{80, 120, 120}
	got := tableWidths(want, minWidth, 250)
	total := float32(0)
	for i := range got {
		total += got[i]
		if got[i] != minWidth[i] {
			t.Errorf("column %d = %v, want minimum %v", i, got[i], minWidth[i])
		}
	}
	if total <= 250 {
		t.Errorf("minimum widths total %v, want them to overflow and scroll", total)
	}
}

func TestLongestUnbrokenKeepsWordsAndSplitsCJK(t *testing.T) {
	if got := longestUnbroken("中文 supercalifragilistic 短"); got != "supercalifragilistic" {
		t.Errorf("longest unbroken = %q", got)
	}
	if got := longestUnbroken("这是一段可以逐字换行的中文"); got != "" {
		t.Errorf("CJK has unbroken run %q", got)
	}
}
