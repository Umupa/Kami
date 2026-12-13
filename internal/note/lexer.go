package note

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Markup indexes line boundaries and fence state. Reuse the unchanged
// prefix and stop lexing when the suffix has the same incoming state.
type Markup struct {
	text  string
	lines []lineStart
	spans []Span
}
type lineStart struct {
	offset, at, index int
	fence             bool
}

func (m *Markup) Update(text string) []Span {
	if text == m.text {
		return m.spans
	}
	first := 0
	for first < len(m.lines) {
		start := m.lines[first].offset
		end := len(m.text)
		if first+1 < len(m.lines) {
			end = m.lines[first+1].offset
		}
		if end > len(text) || text[start:end] != m.text[start:end] || end == len(m.text) && m.text[end-1] != '\n' {
			break
		}
		first++
	}
	mark := lineStart{}
	if first < len(m.lines) {
		mark = m.lines[first]
	} else if first > 0 {
		mark = m.lines[first-1]
		first--
	}
	old := m.lines
	tail := len(old)
	for tail > first+1 {
		start := old[tail-1].offset
		end := len(m.text)
		if tail < len(old) {
			end = old[tail].offset
		}
		delta := len(text) - len(m.text)
		if start+delta <= mark.offset || text[start+delta-1] != '\n' || text[start+delta:end+delta] != m.text[start:end] {
			break
		}
		tail--
	}
	insert := make([]Span, 0, 16)
	lines := make([]lineStart, 0, 8)
	if len(old) == 0 {
		insert = make([]Span, 0, len(text)/11)
		lines = make([]lineStart, 0, strings.Count(text, "\n")+1)
	}
	cur := mark
	for line := range strings.Lines(text[mark.offset:]) {
		if tail < len(old) && cur.offset == old[tail].offset+len(text)-len(m.text) {
			if cur.fence == old[tail].fence {
				break
			}
			tail++
		}
		cur.index = mark.index + len(insert)
		lines = append(lines, cur)
		insert, cur.at, cur.fence = lexLine(insert, line, cur.at, cur.fence)
		cur.offset += len(line)
	}
	if len(old) == 0 {
		m.spans, m.lines = insert, lines
	} else {
		end := len(m.spans)
		if tail < len(old) {
			end = old[tail].index
			shift := cur.at - old[tail].at
			if shift != 0 {
				for i := end; i < len(m.spans); i++ {
					m.spans[i].Start += shift
					m.spans[i].End += shift
				}
			}
			for i := tail; i < len(old); i++ {
				old[i].at += shift
				old[i].offset += len(text) - len(m.text)
				old[i].index += mark.index + len(insert) - end
			}
		}
		m.spans = slices.Replace(m.spans, mark.index, end, insert...)
		m.lines = slices.Replace(old, first, tail, lines...)
	}
	m.text = text
	return m.spans
}

// Lines returns a half-open interval of span indices for a viewport.
func (m *Markup) Lines(first, last int) (int, int) {
	index := func(i int) int {
		if i >= len(m.lines) {
			return len(m.spans)
		}
		return m.lines[max(0, i)].index
	}
	return index(first), index(last)
}

// Highlight returns rune spans in painting order. A fence protects its
// contents from the inline scanner.
func Highlight(text string) []Span {
	var spans []Span
	if len(text) > 1024 {
		spans = make([]Span, 0, len(text)/11)
	}
	at, fence := 0, false
	for line := range strings.Lines(text) {
		spans, at, fence = lexLine(spans, line, at, fence)
	}
	return spans
}

func white(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\f' }
func bullet(s string) (start, end int) {
	for start < len(s) && white(s[start]) {
		start++
	}
	if start == len(s) {
		return 0, 0
	}
	i := start
	switch s[i] {
	case '-', '*', '+':
		i++
	default:
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start || i == len(s) || s[i] != ')' && s[i] != '.' {
			return 0, 0
		}
		i++
	}
	if i == len(s) || !white(s[i]) {
		return 0, 0
	}
	end = i
	for i < len(s) && white(s[i]) {
		i++
	}
	if i+3 < len(s) && s[i] == '[' && strings.IndexByte(" xX", s[i+1]) >= 0 && s[i+2] == ']' && white(s[i+3]) {
		end = i + 3
	}
	return start, end
}

func lexLine(dst []Span, line string, at int, fence bool) ([]Span, int, bool) {
	s := strings.TrimSuffix(line, "\n")
	size := utf8.RuneCountInString(s)
	next := at + size + len(line) - len(s)
	if size == 0 {
		return dst, next, fence
	}
	trimmed := strings.TrimSpace(s)
	if toggle := strings.HasPrefix(trimmed, "```"); toggle || fence {
		return append(dst, Span{at, at + size, Code}), next, toggle != fence
	}
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	switch {
	case n > 0 && n <= 6 && n < len(s) && white(s[n]):
		dst = append(dst, Span{at, at + size, Heading}, Span{at, at + n, Mark})
	case strings.HasPrefix(trimmed, ">"):
		pos := at + utf8.RuneCountInString(s[:strings.IndexByte(s, '>')])
		dst = append(dst, Span{at, at + size, Quote}, Span{pos, pos + 1, Mark})
	default:
		if start, end := bullet(s); end > start {
			dst = append(dst, Span{at + start, at + end, Mark})
		}
	}
	// Byte positions only ever advance within each class. Keep the
	// precedence of nested strong, code, image and URL spans.
	if strings.Contains(s, "**") || strings.Contains(s, "__") {
		prev, pos := 0, at
		for i := 0; i+1 < len(s); i++ {
			ch := s[i]
			if ch != '*' && ch != '_' || s[i+1] != ch {
				continue
			}
			j := strings.IndexByte(s[i+2:], ch)
			if j < 1 {
				continue
			}
			end := i + 2 + j
			if end+1 < len(s) && s[end+1] == ch {
				start := pos + utf8.RuneCountInString(s[prev:i])
				pos = start + utf8.RuneCountInString(s[i:end+2])
				dst = append(dst, Span{start, pos, Strong})
				prev, i = end+2, end+1
			}
		}
	}
	if strings.IndexByte(s, '`') >= 0 {
		start, pos := -1, at
		for _, r := range s {
			if r == '`' {
				if start >= 0 && pos > start+1 {
					dst = append(dst, Span{start, pos + 1, Code})
					start = -1
				} else {
					start = pos
				}
			}
			pos++
		}
	}
	if strings.Contains(s, "![") {
		prev, pos := 0, at
		for _, m := range imageRe.FindAllStringIndex(s, -1) {
			start := pos + utf8.RuneCountInString(s[prev:m[0]])
			pos = start + utf8.RuneCountInString(s[m[0]:m[1]])
			dst = append(dst, Span{start, pos, Link})
			prev = m[1]
		}
	}
	prev, pos := 0, at
	for i := 0; i < len(s); {
		j := strings.Index(s[i:], "http")
		if j < 0 {
			break
		}
		i += j
		end := i + 4
		if end < len(s) && s[end] == 's' {
			end++
		}
		if !strings.HasPrefix(s[end:], "://") {
			i = end
			continue
		}
		end += 3
		k := end
		for k < len(s) && s[k] < utf8.RuneSelf && strings.IndexByte(" \t\r\f<>()[]{}\"'`", s[k]) < 0 {
			k++
		}
		if k > end {
			start := pos + utf8.RuneCountInString(s[prev:i])
			dst = append(dst, Span{start, start + len(trimURL(s[i:k])), Link})
			pos, prev = start+k-i, k
		}
		i = k
	}
	return dst, next, fence
}
