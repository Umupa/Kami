package design

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const (
	tableMinColumn = 6
	tableGap       = 1
)

// FitTables builds Markdown tables within the panel's content width. Short
// columns keep their natural width, long columns share what is left and
// wrap, and the table scrolls sideways only when even the minimum widths do
// not fit.
func FitTables(th *markdown.Theme) func(*ui.Context, *parser.Document, int) bool {
	return func(c *ui.Context, d *parser.Document, i int) bool {
		if i < 0 || i >= d.Len() || d.Block(i).Kind != parser.Table {
			return false
		}
		table := d.Block(i)
		cols := len(table.Align)
		if cols == 0 {
			return false
		}
		rows := tableRows(d, i, cols)
		if len(rows) == 0 {
			return false
		}

		font := th.FontSize
		if font <= 0 {
			font = 14
		}
		padX := font * th.TableCellPadding[0]
		padY := font * th.TableCellPadding[1]
		minContent := tableMinColumn * font
		need := make([]float32, cols)
		minimum := make([]float32, cols)
		for _, row := range rows {
			weight := 400
			if row.header {
				weight = th.StrongWeight
			}
			for k, raw := range row.cells {
				style := ui.Span{Text: raw, Font: th.Font, Size: font, Weight: weight}
				w, _ := c.MeasureText(0, style)
				need[k] = max(need[k], w)
				if token := longestUnbroken(raw); token != "" {
					style.Text = token
					tw, _ := c.MeasureText(0, style)
					minimum[k] = max(minimum[k], tw)
				}
			}
		}

		want := make([]float32, cols)
		minWidth := make([]float32, cols)
		for k := range cols {
			want[k] = need[k] + 2*padX + tableGap
			minWidth[k] = min(need[k], max(minContent, minimum[k])) + 2*padX + tableGap
		}
		width := float32(0)
		if w, h := c.Size(); w > 0 && h > 0 {
			width = w - 2*SpaceX - 1
		}
		widths := tableWidths(want, minWidth, width)

		scroll := ui.ScrollHorizontal(c).AlignSelf(ui.Stretch)
		scroll.Children(func() {
			grid := ui.Column(c).Border(1, th.TableBorder).Radius(font * 0.3).Clip().Shrink(0).Role(ui.RoleTable)
			grid.Children(func() {
				for n, row := range rows {
					rowEl := ui.Row(c).Role(ui.RoleRow).AlignItems(ui.Stretch)
					if row.header {
						rowEl.Background(th.TableHeader)
					} else if n%2 == 1 && th.TableStripe.A > 0 {
						rowEl.Background(th.TableStripe)
					}
					if n > 0 {
						rowEl.BorderWidth(1, 0, 0, 0).BorderColor(th.TableBorder)
					}
					rowEl.Children(func() {
						for k, raw := range row.cells {
							box := ui.Column(c).Width(widths[k]).Padding(padY, padX).Role(ui.RoleCell)
							if row.header {
								box.FontWeight(th.StrongWeight).Role(ui.RoleColumnHeader)
							}
							if k > 0 {
								box.BorderWidth(0, 0, 0, 1).BorderColor(th.TableBorder)
							}
							align := ui.Start
							switch table.Align[k] {
							case parser.AlignCenter:
								align = ui.Center
							case parser.AlignRight:
								align = ui.End
							}
							box.Children(func() {
								opts := markdown.Options{
									Theme:          th,
									Extensions:     d.Extensions(),
									ShareSelection: true,
								}
								markdown.View(c, raw, &opts).FillWidth().TextAlign(align)
							})
						}
					})
				}
			})
		})
		return true
	}
}

func longestUnbroken(s string) string {
	var longest, token strings.Builder
	flush := func() {
		if token.Len() > longest.Len() {
			longest.Reset()
			longest.WriteString(token.String())
			token.Reset()
		} else {
			token.Reset()
		}
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.Is(unicode.Han, r) ||
			unicode.Is(unicode.Hiragana, r) || unicode.Is(unicode.Katakana, r) ||
			unicode.Is(unicode.Hangul, r) {
			flush()
			continue
		}
		token.WriteRune(r)
	}
	flush()
	return longest.String()
}

type designTableRow struct {
	header bool
	cells  []string
}

func tableRows(d *parser.Document, i, cols int) []designTableRow {
	table := d.Block(i)
	var rows []designTableRow
	for r := i + 1; r < table.Next; r = d.Block(r).Next {
		block := d.Block(r)
		if block.Kind != parser.TableRow {
			continue
		}
		row := designTableRow{header: block.Header}
		for cell := r + 1; cell < block.Next && len(row.cells) < cols; cell = d.Block(cell).Next {
			cb := d.Block(cell)
			if cb.Kind != parser.TableCell {
				continue
			}
			row.cells = append(row.cells, strings.TrimSpace(d.Source()[cb.Start:cb.End]))
		}
		rows = append(rows, row)
	}
	return rows
}

// tableWidths distributes available width between columns without shrinking
// short columns first. Width is the space inside the table's outer border.
func tableWidths(want, minWidth []float32, width float32) []float32 {
	widths := make([]float32, len(want))
	sumWant, sumMin := float32(0), float32(0)
	for i := range want {
		sumWant += want[i]
		sumMin += minWidth[i]
	}
	if sumWant <= width || width <= 0 {
		copy(widths, want)
		return widths
	}
	if sumMin >= width {
		copy(widths, minWidth)
		return widths
	}

	lo, hi := float32(0), float32(0)
	for _, w := range want {
		hi = max(hi, w)
	}
	for range 32 {
		mid := (lo + hi) / 2
		total := float32(0)
		for i := range want {
			total += min(want[i], max(minWidth[i], mid))
		}
		if total <= width {
			lo = mid
		} else {
			hi = mid
		}
	}
	used := float32(0)
	for i := range want {
		widths[i] = min(want[i], max(minWidth[i], lo))
		used += widths[i]
	}
	left := width - used
	for i := range widths {
		if left <= 0 {
			break
		}
		add := min(want[i]-widths[i], left)
		widths[i] += add
		left -= add
	}
	return widths
}
