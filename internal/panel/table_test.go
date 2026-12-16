package panel

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/Umupa/Kami/internal/design"
)

func TestTableFitsResultWidthAndWraps(t *testing.T) {
	long := "这是一段很长的说明文字，用来确认表格会按当前面板宽度换行，而不是向右滚动；这里继续补充更多内容，确保即使说明列占满剩余宽度，文字仍然需要自然折成多行。"
	reply := fmt.Sprintf("| 事项 | 说明 | 截止 |\n| --- | --- | --- |\n| 面板唤起 | %s | 周五 |\n", long)
	h := newHarness(t, script{pieces: []string{reply}})
	h.tt.Frame()
	if err := h.tt.Click("原文"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("整理表格")
	h.tt.Key(0, ui.KeyEnter)
	h.drain()
	h.tt.Advance(2 * time.Second)

	cell, ok := h.tt.Find(long)
	if !ok {
		t.Fatalf("long cell not rendered: %q", h.tt.Texts())
	}
	if line := h.p.sz.Body * design.LineHeightBody; cell.H <= 1.5*line {
		t.Errorf("long cell height = %v, want wrapped text above %v", cell.H, 1.5*line)
	}
	last, ok := h.tt.Find("截止")
	if !ok {
		t.Fatal("last column not rendered")
	}
	if right := last.X + last.W; right > 800+1 {
		t.Errorf("last column right edge = %v, want within the result width 800", right)
	}
	h.snapshotNow("responsive-table")
}
