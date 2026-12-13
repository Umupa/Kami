package panel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Umupa/Kami/internal/macos"
	"github.com/Umupa/Kami/internal/note"
)

// The main thread owns the queue, snapshots and acknowledgements. Workers
// own the filesystem, including a timed-out job until it actually returns.
type fileJob func() func()
type fileQueue struct {
	jobs            []fileJob
	serial          uint64
	pending, failed map[string]*noteWrite
	resume          func()
}
type noteWrite struct {
	store                 *note.Store
	name, text, before    string
	exists, remove, trash bool
}

func (p *Panel) enqueue(work fileJob) {
	f := &p.files
	f.jobs = append(f.jobs, work)
	if len(f.jobs) == 1 {
		p.runFile()
	}
}

func (p *Panel) runFile() {
	f := &p.files
	if len(f.jobs) == 0 {
		if resume := f.resume; resume != nil {
			// Typing or an image completion can race the first quit request.
			// Re-check after the last acknowledgement before resuming quit.
			p.leaveNote()
			if len(f.jobs) > 0 {
				return
			}
			f.resume = nil
			if len(f.failed) == 0 {
				resume()
			} else {
				p.showRecovery()
			}
		}
		return
	}
	work := f.jobs[0]
	f.serial++
	id := f.serial
	p.after(4*time.Second, func() {
		if f.serial == id && len(f.jobs) > 0 {
			p.notes.err = "仍在等待笔记目录…"
		}
	})
	p.background(func() {
		ack := work()
		p.post(func() {
			if p.notes.err == "仍在等待笔记目录…" {
				p.notes.err = ""
			}
			if ack != nil {
				ack()
			}
			f.jobs[0] = nil
			f.jobs = f.jobs[1:]
			p.runFile()
		})
	})
}

func (p *Panel) showRecovery() {
	if p.win != nil {
		p.closeSetup()
		p.setMode(len(p.modes))
		p.Show()
	}
}

// A canceled MyGo quit also cancels a pending relaunch. Keep the intended
// action so completion can request it again with the original intent.
func (p *Panel) flushFiles(resume func()) bool {
	p.leaveNote()
	if len(p.files.jobs) > 0 {
		if p.files.resume == nil {
			p.files.resume = resume
		}
		return false
	}
	if len(p.files.failed) != 0 {
		p.showRecovery()
		return false
	}
	return true
}

func (p *Panel) Relaunch() {
	if p.deps.Relaunch != nil && p.flushFiles(p.Relaunch) {
		p.deps.Relaunch()
	}
}

func (p *Panel) saveNote()  { p.queueNote(false) }
func (p *Panel) leaveNote() { p.queueNote(true) }

func (p *Panel) queueNote(leaving bool) {
	n := &p.notes
	if n.store == nil {
		return
	}
	blank := strings.TrimSpace(n.text) == ""
	if n.cur == "" {
		// A directory scan may still be running or may have failed.
		if !blank {
			p.startNote(n.text)
		}
		return
	}
	if blank && !leaving {
		return
	}
	key := filepath.Join(n.store.Dir, n.cur)
	before, exists := n.saved, n.exists
	if prev := p.files.pending[key]; prev != nil {
		if prev.trash {
			return
		}
		before, exists = prev.text, !prev.remove
	}
	if draft := p.files.failed[key]; draft != nil {
		if !draft.trash {
			draft.text = n.text
		}
		return
	}
	if blank && !exists || !blank && n.text == before && exists {
		return
	}
	w := &noteWrite{store: n.store, name: n.cur, text: n.text, before: before, exists: exists, remove: blank}
	if !blank {
		p.dropNote(n.cur)
		n.all = append([]note.Note{{Name: n.cur, Text: n.text, Modified: time.Now()}}, n.all...)
	}
	p.submitWrite(w)
}

func (p *Panel) submitWrite(w *noteWrite) {
	f := &p.files
	if f.pending == nil {
		f.pending = map[string]*noteWrite{}
		f.failed = map[string]*noteWrite{}
	}
	key := filepath.Join(w.store.Dir, w.name)
	f.pending[key] = w
	p.enqueue(func() func() {
		var err error
		var mod time.Time
		switch {
		case w.remove || w.trash:
			if err = w.store.Check(w.name, w.before, w.exists); err == nil {
				if w.trash {
					err = w.store.Delete(w.name)
					var waiting *macos.PendingTrash
					if errors.As(err, &waiting) && <-waiting.Done {
						err = nil
						w.store.TrashImages(w.name)
					}
				} else {
					err = w.store.Remove(w.name)
				}
			}
		default:
			mod, err = w.store.Save(w.name, w.text, w.before, w.exists)
		}
		entry := note.Note{Name: w.name, Text: w.text, Modified: mod}.Indexed()
		return func() {
			n := &p.notes
			same := n.store != nil && n.store.Dir == w.store.Dir
			current := same && w.name == n.cur
			if f.pending[key] != w {
				return
			}
			delete(f.pending, key)
			if err != nil {
				if w.trash {
					if same {
						n.err = "没能移到废纸篓，请重新检查文件"
						p.refreshNotes()
					}
					return
				}
				if current {
					w.text = n.text
				}
				f.failed[key] = w
				n.err = "笔记未保存"
				if errors.Is(err, note.ErrConflict) {
					n.err = "文件已在别处修改"
				}
				return
			}
			delete(f.failed, key)
			if !same {
				return
			}
			if len(f.failed) == 0 {
				n.err = ""
			}
			p.dropNote(w.name)
			if w.trash {
				delete(n.carets, w.name)
				if current {
					n.cur, n.text, n.saved, n.seen, n.exists = "", "", "", "", false
					if len(n.all) > 0 {
						p.openNote(n.all[0].Name)
					} else {
						p.startNote("")
					}
				}
				return
			}
			if current {
				n.saved, n.exists = w.text, !w.remove
			}
			if !w.remove {
				n.all = append([]note.Note{entry}, n.all...)
				note.Sort(n.all)
			}
		}
	})
}

func (p *Panel) deleteNote(name string) {
	n := &p.notes
	if n.store == nil || name == "" {
		return
	}
	key := filepath.Join(n.store.Dir, name)
	if p.files.failed[key] != nil {
		return
	}
	before := ""
	exists := false
	for _, m := range n.all {
		if m.Name == name {
			before, exists = m.Text, true
			break
		}
	}
	if prev := p.files.pending[key]; prev != nil {
		if prev.trash || prev.remove {
			return
		}
		before, exists = prev.text, true
	}
	if !exists {
		if n.cur == name {
			n.text = ""
		}
		return
	}
	p.submitWrite(&noteWrite{store: n.store, name: name, before: before, exists: true, trash: true})
}

func (p *Panel) recoverFile(key string, copyDraft bool) {
	w := p.files.failed[key]
	if w == nil || p.files.pending[key] != nil {
		return
	}
	n := &p.notes
	current := n.store != nil && n.store.Dir == w.store.Dir && n.cur == w.name
	if current {
		w.text = n.text
	}
	draft := *w
	p.files.pending[key] = w
	p.enqueue(func() func() {
		var err error
		var saved note.Note
		if copyDraft {
			name := draft.store.NewName(func(name string) bool { return name == draft.name })
			saved.Modified, err = draft.store.Save(name, draft.text, "", false)
			saved.Name, saved.Text = name, draft.text
		} else {
			saved, err = draft.store.Read(draft.name)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
				saved = note.Note{Name: draft.name}
			}
		}
		return func() {
			delete(p.files.pending, key)
			if err != nil {
				n.err = "无法恢复笔记"
				return
			}
			if w.text != draft.text {
				return
			}
			delete(p.files.failed, key)
			if len(p.files.failed) == 0 {
				n.err = ""
			}
			if n.store == nil || n.store.Dir != draft.store.Dir {
				return
			}
			if n.cur == draft.name && n.text == draft.text {
				n.cur, n.text, n.saved, n.seen, n.exists = saved.Name, saved.Text, saved.Text, saved.Text, !saved.Modified.IsZero()
				n.focusNote = true
			}
			p.refreshNotes()
		}
	})
}
