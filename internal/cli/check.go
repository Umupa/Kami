package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/llm"
)

// checkTimeout bounds the check.
const checkTimeout = 60 * time.Second

// checkResult is the model's check, as --json prints it.
type checkResult struct {
	OK      bool       `json:"ok"`
	Model   string     `json:"model"`
	Millis  int64      `json:"ms"`
	Reply   string     `json:"reply,omitempty"`
	Problem *checkFail `json:"error,omitempty"`
}

type checkFail struct {
	Kind    string `json:"kind"`
	Status  int    `json:"status,omitempty"`
	Message string `json:"message"`
}

// runCheck validates config.json, then sends the model a small request: the
// user's configuration works when it answers.
func runCheck(env *Env, args []string) int {
	fs := flag.NewFlagSet("Kami check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	verbose := fs.Bool("verbose", false, "")
	jsonOut := fs.Bool("json", false, "")
	for i, arg := range args {
		if arg == "--" && i+1 < len(args) {
			arg = args[i+1]
		} else if err := fs.Parse([]string{arg}); err == nil && fs.NArg() == 0 {
			continue
		}
		fmt.Fprintf(env.Stderr, "无效参数：%s\n用法：Kami check [--verbose] [--json]\n", arg)
		return ExitUsage
	}

	cfg, err := readConfig(env)
	if err != nil {
		return checkConfigFailed(env, *jsonOut, err)
	}
	if cfg.Model == nil {
		return checkConfigFailed(env, *jsonOut, errors.New("还没有配置模型：在 config.json 里写上 model。"))
	}

	client := env.Client
	if client == nil {
		client = llm.HTTP{}
	}
	r := checkModel(env, client, *cfg.Model, *verbose && !*jsonOut)
	if *jsonOut {
		data, _ := json.Marshal(r)
		fmt.Fprintf(env.Stdout, "%s\n", data)
	} else {
		printCheck(env.Stdout, r)
	}
	if !r.OK {
		return ExitCheckFailed
	}
	return ExitOK
}

func checkModel(env *Env, client llm.Client, m config.Model, verbose bool) checkResult {
	r := checkResult{Model: llm.Redact(m.Model, m)}
	key := m.APIKey
	if key == "" && m.Auth != config.AuthNone {
		r.Problem = &checkFail{Kind: "config", Message: "model 没有 apiKey：在 config.json 的 model 里加上 apiKey。"}
		return r
	}
	if verbose {
		printRequest(env.Stdout, llm.PingRequest(m, key))
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	reply, took, err := llm.Ping(ctx, client, m, key)
	r.Millis = took.Milliseconds()
	r.Reply = replyPreview(llm.Redact(reply, m))
	if err != nil {
		r.Problem = &checkFail{Kind: "unknown", Message: err.Error()}
		var le *llm.Error
		if errors.As(err, &le) {
			r.Problem = &checkFail{Kind: le.Kind.String(), Status: le.Status, Message: le.Detail}
		} else if ctx.Err() != nil {
			r.Problem = &checkFail{Kind: "timeout", Message: "模型服务在一分钟内没有响应。"}
		}
		r.Problem.Message = llm.Redact(r.Problem.Message, m)
		return r
	}
	r.OK = true
	return r
}

func replyPreview(reply string) string {
	const limit = 200
	if n := utf8.RuneCountInString(reply); n > limit {
		return fmt.Sprintf("%.*s…（共 %d 个字符）", limit, reply, n)
	}
	return reply
}

func printCheck(w io.Writer, r checkResult) {
	if r.OK {
		fmt.Fprintf(w, "✓ %s：可用，%d ms，回复「%s」\n", r.Model, r.Millis, r.Reply)
		return
	}
	fmt.Fprintf(w, "✗ %s：%s", r.Model, r.Problem.Kind)
	if r.Problem.Status != 0 {
		fmt.Fprintf(w, "（HTTP %d）", r.Problem.Status)
	}
	fmt.Fprintln(w)
	if r.Problem.Message != "" {
		fmt.Fprintln(w, " ", r.Problem.Message)
	}
	switch {
	case r.Problem.Kind == llm.KindLocal.String():
		fmt.Fprintln(w, "  请检查本机模型服务的地址和端口，并确认服务已启动。")
	case r.Problem.Status == 402:
		fmt.Fprintln(w, "  请检查服务商账户余额和可用额度。")
	}
}

// printRequest shows what check sends, with the key masked.
func printRequest(w io.Writer, req llm.Request) {
	h, body, err := llm.Preview(req)
	if err != nil {
		fmt.Fprintf(w, "  无法构造请求：%s\n", llm.Redact(err.Error(), req.Model))
		return
	}
	fmt.Fprintf(w, "→ POST %s\n", llm.Redact(llm.SafeEndpoint(req.Model.Endpoint), req.Model))
	for _, k := range slices.Sorted(maps.Keys(h)) {
		fmt.Fprintf(w, "  %s: %s\n", k, h.Get(k))
	}
	fmt.Fprintf(w, "%s\n", body)
}

func checkConfigFailed(env *Env, jsonOut bool, err error) int {
	if jsonOut {
		data, _ := json.Marshal(map[string]any{"ok": false, "config": err.Error()})
		fmt.Fprintf(env.Stdout, "%s\n", data)
	} else {
		fmt.Fprintf(env.Stderr, "配置有问题，先修好 config.json：\n%v\n", err)
	}
	return ExitUsage
}
