package config

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the site's copy of the install prompt")

// The site's "交给 Agent 安装" button copies the installation prompt.
const (
	sitePrompt   = "../../site/prompt.js"
	installSteps = `你好！请帮我在这台 Mac 上安装 Kami，再把它连上一个 AI 模型。Kami 需要 macOS 15.2 或更新版本。

先判断你能否在这台 Mac 上执行命令。不能执行时（例如网页端 AI 助手），只按下面的手动步骤指导我，一次一步，等我确认再继续。能执行时，跳到「在本机安装」。

## 手动安装

1. 带我点苹果菜单里的「关于本机」，确认 macOS 至少为 15.2，查看芯片或处理器。系统版本不够就先停下。
2. 打开 https://github.com/Umupa/Kami/releases/latest ，从 Assets 下载对应的 DMG。Apple 芯片选 .arm64.dmg，Intel 处理器选 .amd64.dmg。打开 DMG，把 Kami 拖到「应用程序」，再从那里打开。
3. Kami 使用自签名。遇到拦截弹窗先点「完成」或「取消」保留 Kami，不要点「移到废纸篓」。仅在确认来自官方且信任该应用后，打开「系统设置」里的「隐私与安全性」，找到 Kami，点「仍要打开」并确认。
4. 点菜单栏小狐，打开「模型设置」，按下方「选模型」逐步帮我手动完成连接和保存。密钥只在 Kami 里输入，不发到对话里。确认检测结果后结束，不要继续执行本机安装步骤。

## 在本机安装

先检查 macOS 版本，低于 15.2 就停下并告诉我。

1. 用 ` + "`curl -s https://api.github.com/repos/Umupa/Kami/releases/latest`" + ` 找到最新版本，根据「关于本机」或 sysctl -n hw.optional.arm64 判断芯片（Rosetta 下不要仅凭 uname 判断），按芯片选 DMG：arm64 选名字以 ` + "`.arm64.dmg`" + ` 结尾的，x86_64 选以 ` + "`.amd64.dmg`" + ` 结尾的。没有对应的 DMG 就停下，告诉我这台 Mac 暂时还不能用。
2. 核对 GitHub Release 资产摘要，下载到临时目录并校验 SHA-256，用 ` + "`hdiutil attach -nobrowse`" + ` 挂载，把 Kami.app 复制到 /Applications（已有安装时先询问，保留用户配置），然后卸载 DMG、删掉临时文件。
3. 用 ` + "`open -a Kami`" + ` 打开应用程序里的 Kami。遇到拦截弹窗先点「完成」或「取消」保留 Kami，不要点「移到废纸篓」。仅在确认官方来源且信任自签名应用后，才在「系统设置」的「隐私与安全性」里点「仍要打开」。Kami 只在菜单栏显示一只小狐，第一次打开时会写出下面说到的配置文件和字段说明。

装好后，照下面这段说明帮我接上模型。

---

`
)

// installPrompt is the steps that install Kami, then the configuration
// prompt the app itself gives, for a copy in /Applications with the default
// settings.
func installPrompt(t *testing.T) string {
	t.Helper()
	c, err := Decode(fmt.Appendf(nil, `{"version":%d}`, Version))
	if err != nil {
		t.Fatal(err)
	}
	return installSteps + AgentPrompt(PromptInput{
		Exe:    "/Applications/Kami.app/Contents/MacOS/Kami",
		Dir:    "~/Library/Application Support/Kami",
		Config: c,
	})
}

// TestSiteInstallPrompt keeps the site in sync with the app configuration prompt.
// Run go test ./internal/config -update to regenerate it.
func TestSiteInstallPrompt(t *testing.T) {
	prompt := installPrompt(t)

	text, err := json.Marshal(prompt)
	if err != nil {
		t.Fatal(err)
	}
	var site bytes.Buffer
	site.WriteString("// The prompt that installs Kami and connects a model, which the site's\n")
	site.WriteString("// \"交给 Agent 安装\" button copies. Written by `go test ./internal/config\n")
	site.WriteString("// -update`; do not edit.\n")
	fmt.Fprintf(&site, "window.KAMI_AGENT_PROMPT = %s;\n", text)

	if *update {
		if err := os.WriteFile(sitePrompt, site.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got, err := os.ReadFile(sitePrompt); err != nil || !bytes.Equal(got, site.Bytes()) {
		t.Errorf("%s is out of date; run go test ./internal/config -update", sitePrompt)
	}
}

func TestManualInstallBeforeCommands(t *testing.T) {
	manual, local, ok := strings.Cut(installPrompt(t), "## 在本机安装")
	if !ok || strings.Contains(manual, "curl ") {
		t.Fatal("manual setup must precede shell commands")
	}
	for _, step := range []string{"能否在这台 Mac 上执行命令", "关于本机", "15.2", ".arm64.dmg", ".amd64.dmg", "模型设置", "密钥只在 Kami 里输入"} {
		if !strings.Contains(manual, step) {
			t.Errorf("manual install missing %q", step)
		}
	}
	for _, branch := range []string{manual, local} {
		for _, step := range []string{"「完成」或「取消」保留 Kami", "不要点「移到废纸篓」", "仍要打开"} {
			if !strings.Contains(branch, step) {
				t.Errorf("missing self-signed app guidance %q", step)
			}
		}
	}
}
