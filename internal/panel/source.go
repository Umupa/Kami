package panel

import (
	"strings"
	"unicode/utf8"
)

// CoreText shapes a paragraph as a unit, even with indexed storage.
// Bound the size of the editable fragment, never the actual request.
const largeSource = 32 << 10

type sourceEditor struct {
	textBinding
	full               string
	bounds             []int
	page, anchor, head int
	undo, pasted       string
}

func splitText(s string, limit int) int {
	if len(s) <= limit {
		return len(s)
	}
	i := limit
	if k := strings.LastIndexAny(s[:i], " \n\t"); k > limit*3/4 {
		return k + 1
	}
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return i
}

func (e *sourceEditor) paged() bool { return len(e.bounds) > 2 }

func (e *sourceEditor) prepare(value *string) {
	if e.buf == nil || *value != e.full {
		e.full = *value
		if e.full != e.pasted {
			e.undo, e.pasted = "", ""
		}
		e.bounds = e.bounds[:0]
		e.page = 0
		if len(e.full) > largeSource {
			for i := 0; i < len(e.full); {
				e.bounds = append(e.bounds, i)
				i += splitText(e.full[i:], 3072)
			}
			e.bounds = append(e.bounds, len(e.full))
		}
	}
	if !e.paged() {
		e.sync(value)
		e.full = *value
		return
	}
	start, end := e.bounds[e.page], e.bounds[e.page+1]
	fragment := e.full[start:end]
	e.sync(&fragment)
	if fragment != e.full[start:end] {
		e.full = e.full[:start] + fragment + e.full[end:]
		*value = e.full
		for i := e.page + 1; i < len(e.bounds); i++ {
			e.bounds[i] += len(fragment) - (end - start)
		}
		if len(fragment) > largeSource || len(e.full) < largeSource/2 {
			e.full = ""
			e.prepare(value)
		}
	}
}

func (e *sourceEditor) move(step int) {
	e.page = min(max(e.page+step, 0), len(e.bounds)-2)
	e.buf.Set(e.full[e.bounds[e.page]:e.bounds[e.page+1]])
	e.seen, e.version = e.buf.String(), e.buf.Version()
}

func (e *sourceEditor) paste(value *string, text string) bool {
	if len(text) < largeSource/2 {
		return false
	}
	e.prepare(value)
	a, z := min(e.anchor, e.head), max(e.anchor, e.head)
	offset := 0
	if e.paged() {
		offset = e.bounds[e.page]
	}
	start, end := offset+len(e.buf.Slice(0, a)), offset+len(e.buf.Slice(0, z))
	e.undo = *value
	*value = (*value)[:start] + text + (*value)[end:]
	e.pasted = *value
	return true
}

func (e *sourceEditor) undoPaste(value *string) bool {
	if e.pasted == "" || *value != e.pasted {
		return false
	}
	*value = e.undo
	e.pasted, e.undo = "", ""
	return true
}
