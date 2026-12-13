package panel

import (
	"context"
	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/session"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestRetryEmptyFollow(t *testing.T) {
	count := 0
	h := newHarness(t, clientFunc(func(_ context.Context, r llm.Request, write func(string)) error {
		count++
		if count == 2 {
			return &llm.Error{Kind: llm.KindService, Status: 503}
		}
		write("ok")
		return nil
	}))
	h.p.source = "source"
	h.p.run()
	h.drain()
	h.p.follow = "refine"
	h.p.send()
	h.drain()
	if !h.tt.HasText("重试") {
		t.Fatal(h.tt.Texts())
	}
	h.snapshot("retry-follow")
	if err := h.tt.Click("重试"); err != nil {
		t.Fatal(err)
	}
	h.drain()
	if len(h.p.sess.Turns) != 2 || h.p.sess.Last().Ask != "refine" || h.p.sess.Last().Reply != "ok" {
		t.Fatal("retry changed the question")
	}
}
func TestFailedFirstHasNoFollow(t *testing.T) {
	h := newHarness(t, script{})
	h.p.sess = session.New(h.p.modes[0], "example")
	turn := h.p.sess.Last()
	turn.Status = session.Failed
	turn.Err = &llm.Error{Kind: llm.KindConfig, Status: 402}
	h.tt.Frame()
	if h.p.followShown() {
		t.Fatal("no usable reply")
	}
	turn.Reply = "partial"
	h.p.deps.AgentPrompt = func() string { return "agent" }
	h.tt.Frame()
	if err := h.tt.Click("复制配置提示词"); err != nil || h.clip != "agent" {
		t.Fatal(err, h.clip)
	}
	h.tt.Key(ui.Cmd, ui.KeyC)
	if h.clip != "partial" {
		t.Fatal(h.clip)
	}
}
