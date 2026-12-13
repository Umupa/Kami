package panel

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// streamBuffer owns the builder for one request. String exposes only a
// prefix whose bytes WriteString never changes, even across reallocations.
type streamBuffer struct {
	mu               sync.Mutex
	text             strings.Builder
	visible, pending bool
	wake             func()
}

func (b *streamBuffer) append(s string) {
	if s == "" {
		return
	}
	b.mu.Lock()
	b.text.WriteString(s)
	notify := b.visible && !b.pending
	if notify {
		b.pending = true
	}
	b.mu.Unlock()
	if notify && b.wake != nil {
		b.wake()
	}
}

func (b *streamBuffer) snapshot(visible bool) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.visible, b.pending = visible, false
	return b.text.String()
}

func (p *Panel) readStream() {
	if b := p.streams[p.sess]; b != nil {
		p.sess.Last().Reply = b.snapshot(!p.hidden && p.setup == nil && !p.updating && !p.noteMode())
	}
}

// textBinding keeps the main-thread string and the indexed editor in
// sync. Only an edit creates a new string. External replacements win.
type textBinding struct {
	buf     *ui.TextBuffer
	seen    string
	version uint64
}

func (b *textBinding) sync(value *string) *ui.TextBuffer {
	if b.buf == nil {
		b.buf = ui.NewTextBuffer(*value)
	} else if *value != b.seen {
		b.buf.Set(*value)
	} else if b.version != b.buf.Version() {
		*value = b.buf.String()
	}
	b.seen, b.version = *value, b.buf.Version()
	return b.buf
}
