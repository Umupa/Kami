package panel

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/operator"
)

// setupHarness drives a panel with the app's real configuration prompt.
type setupHarness struct {
	*harness
}

func newSetupHarness(t *testing.T, client llm.Client, configJSON string) *setupHarness {
	sh := &setupHarness{harness: newHarnessWith(t, client, configJSON)}
	sh.p.deps.Permissions = samplePermissions
	sh.p.deps.AgentPrompt = func() string {
		return config.AgentPrompt(config.PromptInput{
			Exe:    "/Applications/Kami.app/Contents/MacOS/Kami",
			Dir:    "/Users/me/Library/Application Support/Kami",
			Config: sh.p.deps.Store.Snapshot().Config,
		})
	}
	return sh
}

// show opens the same page as the app.
func (sh *setupHarness) show() {
	sh.p.greet()
	sh.drain()
}

// arrive writes config.json and has the panel take it, as the watch does.
func (sh *setupHarness) arrive(configJSON string) {
	sh.t.Helper()
	if err := os.WriteFile(sh.p.deps.Store.Path(), []byte(configJSON), 0o600); err != nil {
		sh.t.Fatal(err)
	}
	sh.p.applyConfig(sh.p.deps.Store.Reload().Config)
	sh.drain()
}

const firstModel = `{"version":1,"model":{"endpoint":"https://api.deepseek.com/chat/completions","format":"chat-completions","model":"deepseek-chat","apiKey":"k"}}`

func TestRejectedRequestCopiesFixPrompt(t *testing.T) {
	rejected := &llm.Error{Kind: llm.KindConfig, Status: 401, Detail: `{"error":{"message":"Incorrect API key provided: ••••"}}`}
	sh := newSetupHarness(t, clientFunc(func(context.Context, llm.Request, func(string)) error { return rejected }), testConfig)
	sh.tt.SetDark(true)
	sh.tt.Frame()
	sh.tt.Click("原文")
	sh.tt.Type("Hello")
	sh.tt.Key(0, ui.KeyEnter)
	sh.drain()
	if !sh.tt.HasText("⌘C 复制提示词") {
		t.Fatalf("texts %q: want the way to hand the failure on", sh.tt.Texts())
	}
	sh.tt.Key(ui.Cmd, ui.KeyC)
	sh.tt.Frame()
	if sh.clip != sh.p.agentPrompt() || strings.Contains(sh.clip, testAPIKey) {
		t.Errorf("copied %q: want the configuration prompt, never the key", sh.clip)
	}
	if !sh.tt.HasText("已复制") {
		t.Errorf("texts %q: want the copy confirmed", sh.tt.Texts())
	}
	sh.snapshot("failure-config")
}

func TestFirstRunForm(t *testing.T) {
	sh := newSetupHarness(t, script{[]string{"你好"}}, `{"version":1}`)
	sh.p.source = "hello world"
	sh.show()
	if !sh.tt.HasText("接入模型") || sh.clip != "" {
		t.Fatal(sh.tt.Texts())
	}
	sh.snapshot("first-run")
	if err := sh.tt.Click("API Key"); err != nil {
		t.Fatal(err)
	}
	sh.p.setup.draft.APIKey = "local-test"
	sh.tt.Frame()
	if err := sh.tt.Click("测试并使用"); err != nil {
		t.Fatal(err)
	}
	sh.drain()
	sh.drain()
	if sh.p.setup.tab != successTab || sh.p.connection.Reply != "你好" || sh.p.source != "hello world" {
		t.Fatal(sh.tt.Texts())
	}
	sh.snapshot("first-run-connected")
	sh.tt.Key(0, ui.KeyEscape)
	sh.tt.Frame()
	if sh.p.setup != nil || sh.p.sess != nil || sh.p.cfg.Model == nil {
		t.Fatal("settings lost the editor or sent source without consent")
	}
	sh.tt.Key(ui.Cmd, ui.KeyComma)
	sh.tt.Frame()
	if sh.p.setup == nil || sh.p.setup.draft.APIKey != "" {
		t.Fatal("missing reentry or disclosed saved key")
	}
	sh.tt.Click("自定义 OpenAI 兼容服务")
	sh.tt.Frame()
	sh.p.setup.draft.Endpoint = "https://example.com/v1"
	sh.tt.Frame()
	sh.snapshot("model-custom")
	if sh.p.setup.candidate(sh.p.cfg.Model).APIKey != "" {
		t.Fatal("credential reused on changed host")
	}
}
func TestSetupTabs(t *testing.T) {
	sh := newSetupHarness(t, script{}, `{"version":1}`)
	sh.show()
	sh.p.setup.path = "/Users/me/Library/Application Support/Kami/config.json"
	sh.tt.Click("交给 Agent")
	sh.tt.Frame()
	sh.tt.Click("查看全文")
	sh.tt.Frame()
	sh.snapshot("first-run-expanded")
	sh.tt.Key(0, ui.KeyEnter)
	sh.tt.Frame()
	if sh.clip != sh.p.agentPrompt() {
		t.Fatal(sh.tt.Texts())
	}
	sh.tt.Click("先看示例")
	sh.tt.Frame()
	if sh.p.connection.Known {
		t.Fatal("sample went online")
	}
	sh.snapshot("first-run-ready")
	sh.p.closeSetup()
	sh.p.source = "/operator change"
	sh.clip = ""
	sh.p.run()
	if sh.clip != "" || sh.p.setup == nil {
		t.Fatal("unconfigured command was silently copied")
	}
	sh.p.closeSetup()
	sh.p.importCaptured("ocr")
	if sh.p.sess != nil || sh.p.source != "ocr" {
		t.Fatal("unconfigured OCR started a session")
	}
}
func TestSetupRealStatusOnly(t *testing.T) {
	sh := newSetupHarness(t, script{}, `{"version":1,`)
	sh.show()
	sh.snapshot("first-run-broken")
	sh.arrive(firstModel)
	if sh.tt.HasText("已连接") || sh.p.connection.Known {
		t.Fatal("untested model")
	}
	sh.p.SetConnection(Connection{Model: sh.p.cfg.Model, Known: true, Err: &llm.Error{Kind: llm.KindConfig, Status: 401}})
	sh.tt.Frame()
	if sh.p.setup.tab == successTab {
		t.Fatal("401 was accepted")
	}
	sh.p.SetConnection(Connection{Model: sh.p.cfg.Model, Known: true, Reply: "你好"})
	sh.tt.Frame()
	if sh.p.setup.tab != successTab {
		t.Fatal(sh.tt.Texts())
	}
}
func TestPermissionChoice(t *testing.T) {
	sh := newSetupHarness(t, script{}, testConfig)
	asked := ""
	sh.p.deps.Asked = func(id string) bool { return id == asked }
	sh.p.deps.RequestPermission = func(id string) { asked = id }
	sh.p.OpenPermissions()
	sh.tt.Frame()
	if err := sh.tt.Click("授权屏幕录制"); err != nil {
		t.Fatal(err)
	}
	sh.tt.Frame()
	if asked != operator.PermScreenRecording || !sh.tt.HasText("重新启动") {
		t.Fatal(sh.tt.Texts())
	}
	sh.snapshot("first-run-permissions")
	sh.tt.Click("完成")
	sh.tt.Frame()
	if sh.p.setup != nil || sh.p.heldOpen {
		t.Fatal("permission screen should be optional")
	}
}

func samplePermissions() []operator.Permission {
	return []operator.Permission{
		{ID: operator.PermAccessibility, Name: "辅助功能", Purpose: "带入选中的文字"},
		{ID: operator.PermInputMonitoring, Name: "输入监控", Purpose: "识别双击快捷键"},
		{ID: operator.PermScreenRecording, Name: "屏幕录制", Purpose: "截图识别"},
	}
}

func TestSetupDiscovery(t *testing.T) {
	sh := newSetupHarness(t, script{[]string{"hello"}}, `{"version":1}`)
	sh.show()
	calls := 0
	sh.p.deps.Discover = func(_ context.Context, gateway bool) ([]llm.Choice, error) {
		calls++
		if gateway {
			return []llm.Choice{{ID: "assistant", Source: "magpie", Endpoint: "http://127.0.0.1:3425/v1/chat/completions"}}, nil
		}
		return []llm.Choice{
			{ID: "local-small", Source: "Ollama", Endpoint: "http://127.0.0.1:11434/v1/chat/completions"},
			{ID: "local-large", Source: "LM Studio", Endpoint: "http://127.0.0.1:1234/v1/chat/completions"},
		}, nil
	}
	if err := sh.tt.Click("本机模型"); err != nil {
		t.Fatal(err)
	}
	sh.drain()
	if calls != 1 || len(sh.p.setup.choices) != 2 {
		t.Fatal(sh.tt.Texts())
	}
	sh.snapshot("model-local")
	if err := sh.tt.Click("LM Studio   ·   local-large"); err != nil {
		t.Fatal(err)
	}
	if sh.p.setup.draft.Model != "local-large" || sh.p.setup.draft.Auth != config.AuthNone {
		t.Fatal("wrong selection")
	}
	sh.tt.Frame()
	sh.tt.Click("已有订阅")
	sh.tt.Frame()
	if calls != 1 {
		t.Fatal("gateway probed before consent")
	}
	sh.snapshot("model-subscription")
	sh.tt.Click("检查本机网关")
	sh.drain()
	sh.tt.Click("测试并使用")
	sh.drain()
	sh.drain()
	if calls != 2 || sh.p.cfg.Model == nil || sh.p.cfg.Model.Model != "assistant" || sh.p.cfg.Model.Auth != config.AuthNone || sh.p.setup.tab != successTab {
		t.Fatal(sh.tt.Texts())
	}
}

func TestSetupFailureAndCancel(t *testing.T) {
	sh := newSetupHarness(t, clientFunc(func(ctx context.Context, req llm.Request, emit func(string)) error {
		return &llm.Error{Kind: llm.KindConfig, Status: 401, Detail: "private-marker"}
	}), `{"version":1}`)
	sh.show()
	var delayed func()
	sh.p.background = func(f func()) { delayed = f }
	sh.p.setup.draft.APIKey = "private-marker"
	sh.tt.Click("测试并使用")
	sh.tt.Frame()
	sh.snapshot("model-loading")
	if !sh.tt.HasText("取消") || delayed == nil {
		t.Fatal(sh.tt.Texts())
	}
	sh.tt.Click("取消")
	delayed()
	sh.drain()
	if sh.p.setup.problem != "" || sh.p.connection.Known {
		t.Fatal("late response from cancelled test")
	}
	sh.tt.Click("测试并使用")
	delayed()
	sh.drain()
	if sh.p.cfg.Model != nil || !strings.Contains(sh.p.setup.problem, "401") || strings.Contains(sh.p.setup.problem, "private-marker") {
		t.Fatal("rejected model saved or diagnostic exposed")
	}
	sh.snapshot("model-error")
}

func TestSetupHiddenQuery(t *testing.T) {
	sh := newSetupHarness(t, script{}, `{"version":1,"model":{"endpoint":"https://example.test/api?token=private-marker","model":"small","format":"chat-completions","apiKey":"mock"}}`)
	sh.p.OpenModel()
	sh.tt.Frame()
	s := sh.p.setup
	if strings.Contains(s.draft.Endpoint, "private-marker") || s.candidate(sh.p.cfg.Model).Endpoint != sh.p.cfg.Model.Endpoint {
		t.Fatal("query exposed or dropped")
	}
	s.draft.Endpoint = "https://new.test/v1"
	if m := s.candidate(sh.p.cfg.Model); m.APIKey != "" || strings.Contains(m.Endpoint, "private-marker") {
		t.Fatal("secret migrated")
	}
}

func TestSetupNarrow(t *testing.T) {
	sh := newSetupHarness(t, script{}, `{"version":1,"fontSize":22}`)
	sh.tt.SetSize(420, 440)
	sh.p.place.maxHeight = 440
	sh.show()
	sh.snapshot("model-narrow")
	sh.tt.Key(0, ui.KeyEscape)
	sh.tt.Frame()
	if sh.p.setup != nil {
		t.Fatal("cannot close a small window")
	}
}

func TestSetupDarkSnapshots(t *testing.T) {
	sh := newSetupHarness(t, script{[]string{"你好"}}, `{"version":1,"theme":"flexoki-night"}`)
	sh.tt.SetDark(true)
	sh.show()
	sh.snapshot("first-run-dark")
	sh.tt.Click("自定义 OpenAI 兼容服务")
	sh.tt.Frame()
	sh.p.setup.draft.Endpoint = "https://example.com/v1"
	sh.tt.Frame()
	sh.snapshot("model-custom-dark")

	sh.p.deps.Permissions = func() []operator.Permission {
		return []operator.Permission{
			{ID: operator.PermAccessibility, Name: "辅助功能", Purpose: "带入选中的文字", Granted: true},
			{ID: operator.PermInputMonitoring, Name: "输入监控", Purpose: "识别双击快捷键"},
			{ID: operator.PermScreenRecording, Name: "屏幕录制", Purpose: "截图识别"},
		}
	}
	sh.p.deps.Asked = func(id string) bool { return id == operator.PermScreenRecording }
	sh.p.OpenPermissions()
	sh.tt.Frame()
	sh.snapshot("first-run-permissions-dark")

	sh2 := newSetupHarness(t, script{[]string{"你好"}}, `{"version":1,"theme":"tokyo-night"}`)
	sh2.tt.SetDark(true)
	sh2.show()
	sh2.p.setup.draft.APIKey = "local-test"
	sh2.tt.Frame()
	sh2.tt.Click("测试并使用")
	sh2.drain()
	sh2.drain()
	sh2.snapshot("first-run-connected-dark")

	sh3 := newSetupHarness(t, clientFunc(func(context.Context, llm.Request, func(string)) error {
		return &llm.Error{Kind: llm.KindConfig, Status: 401, Detail: "bad key"}
	}), `{"version":1,"theme":"flexoki-night","model":{"endpoint":"https://example.com/v1","format":"chat-completions","model":"m","apiKey":"`+testAPIKey+`"}}`)
	sh3.tt.SetDark(true)
	sh3.tt.Frame()
	sh3.tt.Click("原文")
	sh3.tt.Type("Hello")
	sh3.tt.Key(0, ui.KeyEnter)
	sh3.drain()
	sh3.snapshot("failure-config-dark")
}
