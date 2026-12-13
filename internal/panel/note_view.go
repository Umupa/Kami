package panel

import (
	"context"
	"strings"
	"time"

	"github.com/Umupa/Kami/internal/design"
	"github.com/Umupa/Kami/internal/note"
	"github.com/egoist/mygo/ui"
)

type noteSurface struct {
	textBinding
	lines       ui.TextLines
	scroll      ui.ScrollState
	markup      note.Markup
	ranges      []ui.TextRange
	source      string
	palette     *design.Palette
	first, last int
}

func (s *noteSurface) highlight(text string, pal *design.Palette, first, last int) []ui.TextRange {
	if text == s.source && s.palette == pal && first == s.first && last == s.last {
		return s.ranges
	}
	s.source, s.palette, s.first, s.last = text, pal, first, last
	spans := s.markup.Update(text)
	lo, hi := s.markup.Lines(first, last)
	s.ranges = noteRanges(s.ranges[:0], spans[lo:hi], pal)
	return s.ranges
}

func (s *noteSurface) visible(height float32) (int, int) {
	if s.lines.Count() == 0 || height <= 0 {
		return 0, 80
	}
	return max(0, s.lines.At(s.scroll.Y-height)-2), s.lines.At(s.scroll.Y+2*height) + 3
}

func (s *noteSurface) decorate(c *ui.Context, in ui.Element, text string, pal *design.Palette) ui.Element {
	in.TrackScroll(&s.scroll).TrackLines(&s.lines)
	first, last := s.visible(in.Bounds().H)
	in.DrawOver(func(_ *ui.Painter, r ui.Rect) {
		lo, hi := s.visible(r.H)
		if lo < first || hi > last {
			c.Invalidate()
		}
	})
	return in.TextRanges(s.highlight(text, pal, first, last)...)
}

type queryKey struct {
	query, name, text string
	generation        uint64
}

type noteSearch struct {
	key            queryKey
	valid, pending bool
	rows           []note.Match
	cancel         context.CancelFunc
	list           ui.ListState
}

func (n *notes) changed() {
	n.generation++
	if n.search.cancel != nil {
		n.search.cancel()
		n.search.cancel = nil
	}
	n.search.valid = false
}

func (p *Panel) listRows() ([]note.Match, bool) {
	n := &p.notes
	q := &n.search
	key := queryKey{strings.TrimSpace(n.query), n.cur, n.text, n.generation}
	if q.valid && q.key == key {
		return q.rows, !q.pending && key.query != ""
	}
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
	var all []note.Note
	if q.valid && !q.pending && key.name == q.key.name && key.text == q.key.text && key.generation == q.key.generation && strings.HasPrefix(key.query, q.key.query) {
		all = make([]note.Note, len(q.rows))
		for i, r := range q.rows {
			all[i] = r.Note
		}
	} else {
		all = make([]note.Note, 0, len(n.all)+1)
		if n.cur != "" && strings.TrimSpace(n.text) != "" {
			all = append(all, note.Note{Name: n.cur, Text: n.text, Modified: time.Now()}.Indexed())
		}
		for _, f := range n.all {
			if f.Name == n.cur {
				if len(all) > 0 && all[0].Name == n.cur {
					all[0].Modified = f.Modified
				}
				continue
			}
			all = append(all, f)
		}
	}
	q.valid, q.key, q.pending, q.rows = true, key, false, nil
	n.listIdx, n.reveal = 0, true
	if len(all) > 1500 && key.query != "" {
		ctx, cancel := context.WithCancel(context.Background())
		q.pending, q.cancel = true, cancel
		store := n.store
		p.background(func() {
			rows := note.SearchContext(ctx, all, key.query)
			p.post(func() {
				if ctx.Err() != nil || n.store != store || q.key != key {
					return
				}
				cancel()
				q.pending, q.rows, q.cancel = false, rows, nil
				n.reveal = true
			})
		})
		return nil, false
	}
	q.rows = note.Search(all, key.query)
	return q.rows, key.query != ""
}
