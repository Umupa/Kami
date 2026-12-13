// Package cli is the command line of the app's executable. It covers only
// what editing config.json cannot: checking that the configuration works.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/mode"
)

// Exit codes distinguish invalid configuration from a failed service check.
const (
	ExitOK          = 0
	ExitUsage       = 64 // also: the configuration is invalid
	ExitCheckFailed = 69
)

// Env is what a command runs against.
type Env struct {
	// ConfigDir holds config.json and its schema.
	ConfigDir string
	// UserData resolves the directory lazily for commands that need it.
	UserData func() (string, error)
	Version  string
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
	// Client sends check's requests; nil uses HTTP.
	Client llm.Client
}

var processSerialNumber = regexp.MustCompile(`^-psn_[0-9]+_[0-9]+$`)

func launchDefault(arg string) bool {
	switch arg {
	case "-NSDocumentRevisionsDebugMode", "-NSQuitAlwaysKeepsWindows", "-NSDisableAutomaticTermination",
		"-NSFullScreenMenuItemEverywhere", "-ApplePersistenceIgnoreState", "-AppleLanguages", "-AppleLocale", "-AppleInterfaceStyle":
		return true
	}
	return false
}

// Handles excludes only recognized macOS launch arguments.
func Handles(arg string) bool {
	return arg != "--args" && !processSerialNumber.MatchString(arg) && !launchDefault(arg)
}

// CommandArgs skips launch arguments only before the command. A system
// argument must never hide a subsequent command or unknown option.
func CommandArgs(args []string) []string {
	for len(args) > 0 && !Handles(args[0]) {
		arg := args[0]
		args = args[1:]
		if launchDefault(arg) && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			switch args[0] {
			case "check", "help", "version":
				return args
			}
			args = args[1:]
		}
	}
	return args
}

func (env *Env) configDir() (string, error) {
	if env.UserData != nil {
		return env.UserData()
	}
	return env.ConfigDir, nil
}

// Run runs the subcommand args[0] and returns the exit code.
func Run(env *Env, args []string) int {
	if len(args) == 0 {
		return runHelp(env)
	}
	switch args[0] {
	case "check":
		return runCheck(env, args[1:])
	case "help", "-h", "--help":
		if len(args) == 1 {
			return runHelp(env)
		}
	case "version", "-v", "-V", "--version":
		if len(args) == 1 {
			fmt.Fprintln(env.Stdout, "Kami", env.Version)
			return ExitOK
		}
	default:
		kind := "命令"
		if strings.HasPrefix(args[0], "-") {
			kind = "选项"
		}
		fmt.Fprintf(env.Stderr, "不认识的%s：%s\n用法：Kami help | version | check [--verbose] [--json]\n", kind, args[0])
		return ExitUsage
	}
	fmt.Fprintf(env.Stderr, "多余的参数：%s\n用法：Kami %s\n", args[1], args[0])
	return ExitUsage
}

const usage = `用法：Kami <命令> [参数]

设置都在 config.json 里，直接编辑即可，保存后正在运行的应用立即生效。
字段说明见同目录的 config.schema.json。

命令：
  help, -h, --help             显示本帮助
  version, -v, -V, --version   显示版本
  check [--verbose] [--json]   校验配置，并向模型发一个小请求

配置目录：%s
`

func runHelp(env *Env) int {
	dir, err := env.configDir()
	if err != nil {
		fmt.Fprintln(env.Stderr, "找不到配置目录：", err)
		return 1
	}
	fmt.Fprintf(env.Stdout, usage, dir)
	return ExitOK
}

// readConfig reads and validates config.json as the app does.
func readConfig(env *Env) (*config.Config, error) {
	dir, err := env.configDir()
	if err != nil {
		return nil, fmt.Errorf("找不到配置目录：%w", err)
	}
	if err := config.Prepare(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, config.FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读不了配置文件 %s：%w", path, err)
	}
	cfg, err := config.Decode(data)
	if err == nil {
		err = mode.Check(cfg)
	}
	if err != nil {
		// Field names in validation errors can themselves contain credentials.
		var partial struct{ Model config.Model }
		_ = json.Unmarshal(data, &partial)
		return nil, fmt.Errorf("配置文件 %s 有问题：\n%s", path, llm.Redact(err.Error(), partial.Model))
	}
	return cfg, nil
}
