package note

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Kind is what a span of a note's Markdown is.
type Kind int

const (
	Heading Kind = iota + 1
	// Mark is a list's bullet, a task's box, a quote's >, a heading's #.
	Mark
	Strong
	Code
	Quote
	Link
)

// Span is a run of a note's text, in runes, [Start, End).
type Span struct {
	Start, End int
	Kind       Kind
}

var (
	// A URL ends at the first space, bracket, quote or non-ASCII rune, as
	// where Chinese text goes on after it.
	// imageRe is an image's Markdown, as a pasted one: ![alt](path).
	imageRe = regexp.MustCompile(`!\[[^\]\n]*\]\(([^()\s]+)\)`)
	urlRe   = regexp.MustCompile(`https?://[^\s<>()\[\]{}"'` + "`" + `\x{80}-\x{10FFFF}]+`)
)

// URLAt returns the URL around the rune at offset, "" when there is none.
func URLAt(text string, offset int) string {
	at := 0
	for line := range strings.Lines(text) {
		n := utf8.RuneCountInString(line)
		if offset >= at && offset <= at+n {
			for _, m := range urlRe.FindAllStringIndex(line, -1) {
				url := trimURL(line[m[0]:m[1]])
				start := at + utf8.RuneCountInString(line[:m[0]])
				if offset >= start && offset <= start+utf8.RuneCountInString(url) {
					return url
				}
			}
			return ""
		}
		at += n
	}
	return ""
}

// imageWord stands for an image in a note's title and summary.
const imageWord = "[图片]"

// ImageAt returns the path of the image whose Markdown is around the rune
// at offset, "" when there is none.
func ImageAt(text string, offset int) string {
	at := 0
	for line := range strings.Lines(text) {
		n := utf8.RuneCountInString(line)
		if offset >= at && offset <= at+n {
			for _, m := range imageRe.FindAllStringSubmatchIndex(line, -1) {
				start := at + utf8.RuneCountInString(line[:m[0]])
				end := start + utf8.RuneCountInString(line[m[0]:m[1]])
				if offset >= start && offset <= end {
					return line[m[2]:m[3]]
				}
			}
			return ""
		}
		at += n
	}
	return ""
}

// trimURL leaves out the punctuation that ends a sentence after a URL.
func trimURL(url string) string {
	return strings.TrimRight(url, ".,;:!?。，；：！？、")
}
