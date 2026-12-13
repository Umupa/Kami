// Package note keeps the notes: scratch text the user writes in the panel,
// one Markdown file each in a directory of the user's choice. It knows
// nothing of the panel, so that it runs and is tested without a window.
package note

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// Ext is the extension of a note's file.
const Ext = ".md"

// Note is one note as it is on disk.
type Note struct {
	// Name is the file's name, which never changes: it is when the note
	// was made, so that its title can change without a rename.
	Name           string
	Text           string
	Modified       time.Time
	title, summary string
	indexed        bool
}

// Title is the note's first line without its leading Markdown marks.
func (n Note) Title() string {
	if n.indexed {
		return n.title
	}
	return Title(n.Text)
}
func (n Note) Summary() string {
	if n.indexed {
		return n.summary
	}
	return Summary(n.Text)
}
func (n Note) Indexed() Note {
	if !n.indexed {
		n.title, n.summary = Title(n.Text), Summary(n.Text)
		n.indexed = true
	}
	return n
}

type cachedNote struct {
	note    Note
	info    fs.FileInfo
	changed syscall.Timespec
}

const cacheBudget = 24 << 20

// Store reads and writes the notes of a directory. Its methods are safe
// from one goroutine at a time.
type Store struct {
	Dir string
	// Trash moves a file to the Trash; nil removes it for good.
	Trash func(path string) error
	// now is the clock that names new notes.
	now   func() time.Time
	cache map[string]cachedNote
	reads int
}

// NewStore returns the store of dir, which is made on the first write.
func NewStore(dir string, trash func(string) error) *Store {
	return &Store{Dir: dir, Trash: trash, now: time.Now}
}

// Scan holds one directory generation. The caller can yield between
// chunks to handle a pending save before continuing the scan.
type Scan struct {
	entries []os.DirEntry
	cache   map[string]cachedNote
	notes   []Note
	budget  int
}

func (s *Store) List() ([]Note, error) {
	var scan Scan
	notes, _, err := s.ListChunk(&scan, 0)
	return notes, err
}

func (s *Store) ListChunk(scan *Scan, limit int) ([]Note, bool, error) {
	if scan.cache == nil {
		entries, err := os.ReadDir(s.Dir)
		if errors.Is(err, fs.ErrNotExist) {
			s.cache = nil
			return nil, true, nil
		}
		if err != nil {
			return nil, true, err
		}
		scan.entries = entries
		scan.cache = make(map[string]cachedNote, len(entries))
		scan.budget = cacheBudget
		scan.notes = make([]Note, 0, len(entries))
	}
	entries := scan.entries
	count := len(entries)
	if limit > 0 {
		count = min(limit, count)
	}
	for _, e := range entries[:count] {
		if e.IsDir() || !strings.HasSuffix(e.Name(), Ext) || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		name := e.Name()
		stat := info.Sys().(*syscall.Stat_t)
		entry, ok := s.cache[name]
		if !ok || entry.info.Size() != info.Size() || !entry.info.ModTime().Equal(info.ModTime()) || !os.SameFile(entry.info, info) || entry.changed != stat.Ctimespec {
			data, err := os.ReadFile(filepath.Join(s.Dir, name))
			if err != nil {
				continue
			}
			s.reads++
			n := Note{Name: name, Text: string(data), Modified: info.ModTime()}.Indexed()
			entry = cachedNote{n, info, stat.Ctimespec}
		}
		if len(entry.note.Text) <= scan.budget {
			scan.cache[name] = entry
			scan.budget -= len(entry.note.Text)
		}
		scan.notes = append(scan.notes, entry.note)
	}
	scan.entries = entries[count:]
	if len(scan.entries) > 0 {
		return nil, false, nil
	}
	s.cache = scan.cache
	Sort(scan.notes)
	return scan.notes, true, nil
}

// Sort orders notes the most recently edited first, newer names first
// among those edited at once.
func Sort(notes []Note) {
	slices.SortStableFunc(notes, func(a, b Note) int {
		if c := b.Modified.Compare(a.Modified); c != 0 {
			return c
		}
		return strings.Compare(b.Name, a.Name)
	})
}

// Read reads one note.
func (s *Store) Read(name string) (Note, error) {
	path := filepath.Join(s.Dir, name)
	info, err := os.Stat(path)
	if err != nil {
		return Note{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	return Note{Name: name, Text: string(data), Modified: info.ModTime()}, nil
}

// Write saves a note's text through a temporary file, so that a reader
// never sees half of it, and returns its modification time.
func (s *Store) Write(name, text string) (time.Time, error) { return s.write(name, text, false) }

var ErrConflict = errors.New("note changed on disk")

func (s *Store) Check(name, previous string, exists bool) error {
	path := filepath.Join(s.Dir, name)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if exists {
			return ErrConflict
		}
		return nil
	}
	if err != nil {
		return err
	}
	if !exists || !info.Mode().IsRegular() {
		return ErrConflict
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if string(data) != previous {
		return ErrConflict
	}
	return nil
}

func (s *Store) Save(name, text, previous string, exists bool) (time.Time, error) {
	if err := s.Check(name, previous, exists); err != nil {
		return time.Time{}, err
	}
	return s.write(name, text, !exists)
}

func (s *Store) write(name, text string, create bool) (time.Time, error) {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return time.Time{}, err
	}
	tmp, err := os.CreateTemp(s.Dir, ".tmp-*")
	if err != nil {
		return time.Time{}, err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return time.Time{}, err
	}
	if err := tmp.Close(); err != nil {
		return time.Time{}, err
	}
	path := filepath.Join(s.Dir, name)
	if create {
		err = os.Link(tmp.Name(), path)
	} else {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return time.Time{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// NewName names a note made now, unlike any name in taken.
func (s *Store) NewName(taken func(string) bool) string {
	return s.DraftName(func(name string) bool { return taken(name) || s.exists(name) })
}

// DraftName uses only the directory snapshot. The first write reserves
// the actual path with a hard link, even after an external creation.
func (s *Store) DraftName(taken func(string) bool) string {
	base := s.now().Format("2006-01-02-150405")
	name := base + Ext
	for i := 2; taken(name); i++ {
		name = fmt.Sprintf("%s-%d%s", base, i, Ext)
	}
	return name
}

func (s *Store) exists(name string) bool {
	_, err := os.Stat(filepath.Join(s.Dir, name))
	return err == nil
}

// Delete moves a note to the Trash, with the images pasted into it.
func (s *Store) Delete(name string) error {
	if err := s.trash(filepath.Join(s.Dir, name)); err != nil {
		return err
	}
	s.TrashImages(name)
	return nil
}

// Remove deletes the file of an emptied note for good: there is nothing in
// it to get back. A note never written is no error. Its images go to the
// Trash, as no text links them any more.
func (s *Store) Remove(name string) error {
	err := os.Remove(filepath.Join(s.Dir, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	s.TrashImages(name)
	return nil
}

func (s *Store) trash(path string) error {
	if s.Trash == nil {
		return os.Remove(path)
	}
	return s.Trash(path)
}

// Assets is the directory, inside the notes', that keeps pasted images.
const Assets = "assets"

// MaxImage is the largest image a note takes, in bytes.
const MaxImage = 20 << 20

// ErrImageTooLarge is an image over MaxImage.
var ErrImageTooLarge = errors.New("note: image too large")

// imageInfix joins a note's name to its images' numbers: a note named
// after another made in the same second ends in -2, never in -img.
const imageInfix = "-img"

// SaveImage writes an image pasted into the note name, in the format of
// ext (as ".png"), and returns its path relative to the notes' directory,
// which the note links. An image is named after its note, so that it goes
// to the Trash with it.
func (s *Store) SaveImage(name string, data []byte, ext string) (string, error) {
	if len(data) > MaxImage {
		return "", ErrImageTooLarge
	}
	dir := filepath.Join(s.Dir, Assets)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	base := strings.TrimSuffix(name, Ext) + imageInfix
	for i := 1; ; i++ {
		file := fmt.Sprintf("%s%d%s", base, i, strings.ToLower(ext))
		path := filepath.Join(dir, file)
		if _, err := os.Lstat(path); err == nil {
			continue
		}
		tmp, err := os.CreateTemp(dir, ".tmp-*")
		if err != nil {
			return "", err
		}
		defer os.Remove(tmp.Name())
		if _, err := tmp.Write(data); err != nil {
			tmp.Close()
			return "", err
		}
		if err := tmp.Close(); err != nil {
			return "", err
		}
		// A link, unlike a rename, fails when another image took the name
		// meanwhile.
		if err := os.Link(tmp.Name(), path); errors.Is(err, fs.ErrExist) {
			continue
		} else if err != nil {
			return "", err
		}
		return Assets + "/" + file, nil
	}
}

// Images are the paths of the images pasted into the note name.
func (s *Store) Images(name string) []string {
	base := strings.TrimSuffix(name, Ext) + imageInfix
	entries, _ := os.ReadDir(filepath.Join(s.Dir, Assets))
	var paths []string
	for _, e := range entries {
		rest, ok := strings.CutPrefix(e.Name(), base)
		if !ok || e.IsDir() {
			continue
		}
		num, _, _ := strings.Cut(rest, ".")
		if num == "" || strings.Trim(num, "0123456789") != "" {
			continue
		}
		paths = append(paths, filepath.Join(s.Dir, Assets, e.Name()))
	}
	return paths
}

// trashImages moves a note's images to the Trash, as far as it can: an
// image left behind is no harm to the note.
func (s *Store) TrashImages(name string) {
	for _, path := range s.Images(name) {
		_ = s.trash(path)
	}
}

// ImageLink is the Markdown that shows the image at path in a note.
func ImageLink(path string) string { return "![](" + path + ")" }

// Title is text's first line that is not blank, without the Markdown marks
// that start it: a heading's #, a list's bullet or a quote's >. An image
// reads as [图片].
func Title(text string) string {
	for line := range strings.Lines(text) {
		if strings.Contains(line, "![") {
			line = imageRe.ReplaceAllString(line, imageWord)
		}
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "#>")
		line = strings.TrimSpace(line)
		for _, mark := range []string{"- [ ] ", "- [x] ", "- [X] ", "- ", "* ", "+ "} {
			if strings.HasPrefix(line, mark) {
				line = strings.TrimSpace(line[len(mark):])
				break
			}
		}
		if line != "" {
			return line
		}
	}
	return ""
}

// Summary is the first line with text after the title, trimmed: what the
// list shows under a title to tell notes apart.
func Summary(text string) string {
	titled := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if titled {
			if strings.Contains(line, "![") {
				return imageRe.ReplaceAllString(line, imageWord)
			}
			return line
		}
		titled = Title(line) != ""
	}
	return ""
}

// Match is a note that has what was searched for.
type Match struct {
	Note
	// Title are the runes of the title that match, as [start, end) pairs.
	Title [][2]int
	// Line is the line of the text that matches, when the title does not,
	// and Spans the runes of it that match.
	Line  string
	Spans [][2]int
}

// Search returns the notes whose title or text has query, ignoring case, in
// the order given; all of them when query is blank.
func Search(notes []Note, query string) []Match {
	return SearchContext(context.Background(), notes, query)
}

func SearchContext(ctx context.Context, notes []Note, query string) []Match {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out := make([]Match, len(notes))
		for i, n := range notes {
			out[i].Note = n
		}
		return out
	}
	var out []Match
	// Search by a literal, case-invariant anchor when possible. For ASCII
	// words use the two possible first bytes. These byte filters only skip
	// impossible candidates, never dictate Unicode match offsets.
	lead, _ := utf8.DecodeRuneInString(q)
	literal := unicode.SimpleFold(lead) == lead && lead != utf8.RuneError
	ascii := lead >= 'a' && lead <= 'z' && lead != 'i' && lead != 'k'
	exact := literal && strings.IndexFunc(q, func(r rune) bool { return unicode.SimpleFold(r) != r }) < 0
	for i, n := range notes {
		if i%32 == 0 && ctx.Err() != nil {
			return nil
		}
		s := n.Text
		if exact {
			j := strings.Index(s, q)
			if j < 0 && !strings.Contains(s, "![") {
				continue
			}
			if j >= 0 {
				s = s[strings.LastIndexByte(s[:j], '\n')+1:]
			}
		} else if ascii && !strings.Contains(s, "![") {
			if strings.IndexByte(s, byte(lead)) < 0 && strings.IndexByte(s, byte(lead)-32) < 0 {
				continue
			}
		}
		if spans := find(n.Title(), q); len(spans) > 0 {
			out = append(out, Match{Note: n, Title: spans})
			continue
		}
		if ascii {
			j := indexWord(s, q)
			if j < 0 {
				continue
			}
			s = s[strings.LastIndexByte(s[:j], '\n')+1:]
		}
		for line := range strings.Lines(s) {
			line = strings.TrimSpace(line)
			if spans := find(line, q); len(spans) > 0 {
				out = append(out, Match{Note: n, Line: line, Spans: spans})
				break
			}
		}
	}
	return out
}

// indexWord narrows the candidate line without allocating a folded copy.
func indexWord(s, q string) int {
	for i := 0; i < len(s); {
		end := min(i+256, len(s))
		j := strings.IndexByte(s[i:end], q[0])
		if j < 0 {
			j = end - i
		}
		if upper := strings.IndexByte(s[i:i+j], q[0]-32); upper >= 0 {
			j = upper
		}
		i += j
		if i == end {
			continue
		}
		if i == len(s) {
			break
		}
		matched := true
		for k := 1; k < len(q); k++ {
			if i+k >= len(s) {
				matched = false
				break
			}
			a, b := s[i+k], q[k]
			if a >= 128 || b >= 128 {
				return i
			}
			if a >= 'A' && a <= 'Z' {
				a += 32
			}
			if a != b {
				matched = false
				break
			}
		}
		if matched {
			return i
		}
		i++
	}
	return -1
}

func find(s, q string) [][2]int {
	if q == "" {
		return nil
	}
	lower := strings.ToLower(s)
	var spans [][2]int
	at, n := 0, utf8.RuneCountInString(q)
	for {
		i := strings.Index(lower, q)
		if i < 0 {
			return spans
		}
		at += utf8.RuneCountInString(lower[:i])
		spans = append(spans, [2]int{at, at + n})
		at += n
		lower = lower[i+len(q):]
	}
}
