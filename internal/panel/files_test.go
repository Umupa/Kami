package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Umupa/Kami/internal/note"
	"github.com/egoist/mygo/ui"
)

func TestPendingWriteCannotClearANewerDraft(t *testing.T) {
	h := newHarness(t, script{})
	h.enterNotes()
	var blocked func()
	h.p.background = func(fn func()) { blocked = fn }
	h.tt.Type("one")
	h.p.saveNote()
	h.tt.Type(" two")
	if h.p.notes.saved != "" || h.p.notes.text != "one two" {
		t.Fatal("blocked save affected editing")
	}
	count := 0
	if h.p.flushFiles(func() { count++ }) || h.p.flushFiles(func() { count++ }) {
		t.Fatal("quit with a pending write")
	}
	h.p.background = func(fn func()) { fn() }
	blocked()
	h.drain()
	n := &h.p.notes
	if n.text != n.saved || h.noteFiles()[n.cur] != "one two" || count != 1 {
		t.Fatal(n.text, n.saved, count)
	}
}

func TestNoteConflictPreservesBothVersions(t *testing.T) {
	h := newHarness(t, script{})
	h.enterNotes()
	h.p.notes.cur = "2026-01-05-125000.md"
	h.tt.Frame()
	h.tt.Click("笔记")
	h.tt.Type("first")
	h.p.saveNote()
	h.drain()
	n := &h.p.notes
	path := filepath.Join(n.store.Dir, n.cur)
	h.tt.Type(" draft")
	if err := os.WriteFile(path, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	h.p.saveNote()
	h.drain()
	if h.p.files.failed[path] == nil || h.noteFiles()[n.cur] != "external" || n.text != "first draft" {
		t.Fatal("overwrote a version")
	}
	h.snapshot("notes-conflict")
	if err := h.tt.Click("另存副本"); err != nil {
		t.Fatal(err)
	}
	h.drain()
	files := h.noteFiles()
	if len(files) != 2 || files[n.cur] != "first draft" || len(h.p.files.failed) > 0 {
		t.Fatal(files)
	}
}

func TestStaleImageIsRemoved(t *testing.T) {
	h := newHarness(t, script{})
	h.enterNotes()
	h.p.readImage = func(string) (func() ([]byte, error), string) {
		return func() ([]byte, error) { return []byte("sample"), nil }, ".png"
	}
	var blocked func()
	h.p.background = func(fn func()) { blocked = fn }
	h.p.pasteImage("")
	h.tt.Type("new text")
	h.p.background = func(fn func()) { fn() }
	blocked()
	h.drain()
	n := &h.p.notes
	if n.text != "new text" || len(n.store.Images(n.cur)) != 0 {
		t.Fatal("late image inserted or leaked")
	}
}

func TestSearchReusesRowsAndCancelsStaleResults(t *testing.T) {
	h := newHarness(t, script{})
	h.enterNotes()
	n := &h.p.notes
	for i := range 2000 {
		n.all = append(n.all, note.Note{Name: string(rune(0x4e00 + i)), Text: "Example\n" + strings.Repeat("abc ", 50)})
	}
	n.changed()
	n.query = "wrong"
	var jobs []func()
	h.p.background = func(fn func()) { jobs = append(jobs, fn) }
	h.p.listRows()
	h.p.listRows()
	n.query = "example"
	h.p.listRows()
	if len(jobs) != 2 {
		t.Fatal(len(jobs))
	}
	jobs[1]()
	jobs[0]()
	h.drain()
	rows, _ := h.p.listRows()
	if len(rows) != 2000 || len(jobs) != 2 {
		t.Fatal(len(rows), len(jobs))
	}
	n.listOpen = true
	n.focusSearch = true
	h.tt.Frame()
	h.tt.Key(0, ui.KeyDown)
	first, last := n.search.list.Visible()
	if last <= first || last-first > 40 {
		t.Fatal("unexpected viewport", first, last)
	}
}

func TestQuitWhileListing(t *testing.T) {
	h := newHarness(t, script{})
	var blocked func()
	h.p.background = func(f func()) { blocked = f }
	h.p.setMode(len(h.p.modes))
	h.tt.Frame()
	h.tt.Type("draft before scan")
	resumed := 0
	if h.p.flushFiles(func() { resumed++ }) {
		t.Fatal("quit during scan")
	}
	h.p.background = func(f func()) { f() }
	blocked()
	h.drain()
	if resumed != 1 || h.noteFiles()[h.p.notes.cur] != "draft before scan" {
		t.Fatal("lost edits before first directory listing")
	}
}

func TestQuitWaitsForImageLink(t *testing.T) {
	h := newHarness(t, script{})
	h.enterNotes()
	h.p.readImage = func(string) (func() ([]byte, error), string) {
		return func() ([]byte, error) { return []byte("generated"), nil }, ".png"
	}
	var blocked func()
	h.p.background = func(f func()) { blocked = f }
	h.p.pasteImage("")
	called := 0
	if h.p.flushFiles(func() { called++ }) {
		t.Fatal("quit before paste")
	}
	h.p.background = func(f func()) { f() }
	blocked()
	h.drain()
	n := &h.p.notes
	data, err := os.ReadFile(filepath.Join(n.store.Dir, n.cur))
	if called != 1 || err != nil || !strings.Contains(string(data), "![](") || n.text != n.saved {
		t.Fatal("image not referenced on exit")
	}
}

func TestFailedSaveBlocksQuit(t *testing.T) {
	h := newHarness(t, script{})
	h.enterNotes()
	n := &h.p.notes
	if err := os.MkdirAll(n.store.Dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(n.store.Dir, "occupied")
	if err := os.WriteFile(file, []byte("placeholder"), 0600); err != nil {
		t.Fatal(err)
	}
	h.p.setNotesDir(file)
	h.drain()
	n.text = "keep me"
	called := false
	if h.p.flushFiles(func() { called = true }) {
		t.Fatal("quit despite unwritable directory")
	}
	h.drain()
	if called || len(h.p.files.failed) != 1 || n.text != "keep me" {
		t.Fatal("draft missing after write failure")
	}
}
