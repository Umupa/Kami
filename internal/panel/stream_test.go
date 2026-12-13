package panel

import (
	"github.com/Umupa/Kami/internal/config"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestStreamCoalescesAndParks(t *testing.T) {
	calls := 0
	b := &streamBuffer{visible: true, wake: func() { calls++ }}
	for range 5120 {
		b.append("test")
	}
	first := b.snapshot(false)
	if calls != 1 || first != strings.Repeat("test", 5120) {
		t.Fatal(calls, len(first))
	}
	for range 20000 {
		b.append("中文")
	}
	if calls != 1 || b.snapshot(true) != first+strings.Repeat("中文", 20000) {
		t.Fatal(calls)
	}
	b.append("!")
	if calls != 2 || len(first) != 20480 {
		t.Fatal(calls)
	}
}

func TestLargeSourceIsEditableAndReversible(t *testing.T) {
	e := sourceEditor{}
	s := "short"
	e.prepare(&s)
	text := strings.Repeat("𐍈你好\n", 30000)
	e.anchor, e.head = 0, 5
	if !e.paste(&s, text) {
		t.Fatal("paste")
	}
	e.prepare(&s)
	if !e.paged() || s != text || !e.undoPaste(&s) || s != "short" {
		t.Fatal("undo")
	}
	e.prepare(&s)
	s = text
	e.prepare(&s)
	e.move(1)
	start := e.bounds[1]
	e.buf.Replace(0, 0, "编辑")
	e.prepare(&s)
	if s != text[:start]+"编辑"+text[start:] || !utf8.ValidString(s) {
		t.Fatal("lost text")
	}
	var out strings.Builder
	for i := 0; i < len(e.bounds)-1; i++ {
		e.move(i - e.page)
		if !utf8.ValidString(e.seen) {
			t.Fatal("split rune")
		}
		out.WriteString(e.seen)
	}
	if out.String() != s {
		t.Fatal("round trip")
	}
}

func TestNewServiceRequiresConfirmation(t *testing.T) {
	h := newHarness(t, script{[]string{"ok"}})
	h.p.source = "source"
	h.p.run()
	h.drain()
	c := *h.p.cfg
	m := *c.Model
	m.Endpoint = "https://service.test/path?key=private"
	c.Model = &m
	h.p.ApplyConfig(&c)
	h.p.follow = "question"
	h.p.send()
	if h.p.sess.Busy() || !strings.Contains(h.p.notice, "service.test") || strings.Contains(h.p.notice, "private") {
		t.Fatal("history sent or leaked")
	}
	h.p.send()
	h.drain()
	if len(h.p.sess.Turns) != 2 {
		t.Fatal("confirmation did not send")
	}
}

func TestMissingKeyNeverSends(t *testing.T) {
	h := newHarness(t, nil)
	h.p.cfg.Model = &config.Model{Auth: config.AuthBearer}
	h.p.source = "private"
	h.p.run()
	if h.p.sess.Last().Err == nil {
		t.Fatal("missing key accepted")
	}
}
