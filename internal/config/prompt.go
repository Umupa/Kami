package config

import (
	"fmt"
	"path/filepath"
	"strings"
)

// PromptInput is what the configuration prompt points the agent at.
type PromptInput struct {
	// Exe is the app's executable, which is also its command line.
	Exe string
	// Dir holds config.json and its schema.
	Dir    string
	Config *Config
}

// AgentPrompt returns the prompt the user hands a coding agent to set up,
// fix or adjust the model. It is the same in every state: the agent runs
// `Kami check` to learn the state, so a copy never goes stale. It walks the
// user through choosing a service one question at a time, and keeps the key
// out of the conversation. It never contains a key or any configured value.
func AgentPrompt(in PromptInput) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }

	w("你好！请帮我把 Kami 连上一个 AI 模型。Kami 是我 Mac 菜单栏里的翻译、润色和问答小工具，只需要一个又快又便宜的模型。\n\n")
	w("和我说话时请用大白话，一次只问一个问题，给编号选项让我回数字。需要我动手时，告诉我点哪里，然后等我说「好了」。\n\n")

	w("先判断你能否在这台 Mac 上执行命令。不能执行时，请跳过所有命令和文件操作，从菜单栏小狐进入「模型设置」，逐步指导我手动完成。参照下方「选模型」帮我选服务，填写地址和模型名或查找本机模型。密钥只由我在 Kami 里输入。带我检查连接并保存，确认检测结果后结束。不要让我在对话中提供密钥。\n\n")
	w("能在本机执行命令时，请按以下步骤操作。\n\n")
	w("Kami 的命令行：%s\n", quote(in.Exe))
	w("（下文的 `Kami` 都指它，请用带引号的绝对路径运行）\n")
	w("配置文件：%s\n", quote(filepath.Join(in.Dir, FileName)))
	w("字段说明：%s\n\n", quote(filepath.Join(in.Dir, SchemaFileName)))
	w("先读字段说明。运行 `Kami check`，按结果走。第一次运行会创建缺失的文件。只看必要的脱敏字段，不打印配置文件。\n")
	w("- 还没有配置模型 → 带我从头配置。\n- 配置文件有问题 → 直接修好模型部分，其他错误告诉我位置。\n- 请求失败 → 运行 `Kami check --verbose` 定位协议、地址、额度或认证问题。\n- 已经可用 → 告诉我一声，问我想调整什么。\n\n")
	w("## 选模型\n\n1. 有 API Key。优先选择我账户里可用的轻量模型，如 DeepSeek 的 deepseek-flash 或 OpenAI 的 gpt-5-mini。让我在 Kami 的密钥框填写 model.apiKey。\n")
	w("2. 没有 Key，但有订阅。ChatGPT 和 Claude 订阅通常不含 API。只用我明确有权使用的接口。若我已有授权的 magpie 网关，可查 http://127.0.0.1:3425/v1/models。说明额度与保持运行的要求，不读其他应用凭据。\n")
	w("3. 有 Ollama 或 LM Studio。可以从面板的「本机模型」查找。无认证的本机服务（含 magpie）使用 `auth: \"none\"`，按服务返回的模型 ID 选。\n")
	w("4. 暂无可用服务。解释选项的费用和本机要求，也可先看离线示例或写笔记。\n\n")
	w("只修改 model，保存其他字段及请求体数字精度。endpoint 写完整请求地址，别只写基础地址。OpenAI 兼容服务一般以 /v1/chat/completions 结尾，Responses 用 /v1/responses，Anthropic 用 /v1/messages。切换地址不沿用密钥或附加头，不在命令行、日志和对话中传 Key。改完再运行 `Kami check`。\n\n")
	w("回到 Kami，%s，查看真实检测结果。需要带入选区或截图时从菜单栏小狐打开「权限」。\n", openPanel(in.Config))
	return b.String()
}

// openPanel says how the user brings up the panel.
func openPanel(c *Config) string {
	if c == nil {
		return "从菜单栏打开面板"
	}
	if sc, err := ParseShortcut(c.Shortcuts.Panel); err == nil && !sc.IsZero() {
		return "按 " + sc.Glyphs() + " 打开面板"
	}
	return "从菜单栏打开面板"
}

// quote makes a path safe to paste into a shell.
func quote(path string) string {
	if strings.HasPrefix(path, "~/") {
		return `"$HOME/` + strings.TrimPrefix(path, "~/") + `"`
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}
