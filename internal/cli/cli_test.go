package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Umupa/Kami/internal/config"
	"github.com/Umupa/Kami/internal/llm"
)

func TestCommandArgs(t *testing.T) {
	for _, args := range [][]string{nil, {"-psn_0_12345"}, {"-NSDocumentRevisionsDebugMode", "YES"}, {"-AppleLanguages", "(zh-Hans)"}, {"--args"}} {
		if got := CommandArgs(args); len(got) != 0 {
			t.Errorf("launch %q dispatched to CLI", args)
		}
	}
	for _, command := range []string{"version", "check", "help"} {
		if got := CommandArgs([]string{"-NSDocumentRevisionsDebugMode", command}); !slices.Equal(got, []string{command}) {
			t.Errorf("launch default hid command %q", command)
		}
	}
	for _, arg := range []string{"--version", "-v", "-V", "version", "--foo", "-x", "-", "-psn_bad", "-NSBogus", "-AppleBogus", "check"} {
		for _, prefix := range [][]string{nil, {"--args"}, {"-psn_0_42", "-ApplePersistenceIgnoreState", "YES"}} {
			if got := CommandArgs(append(prefix, arg)); !slices.Equal(got, []string{arg}) {
				t.Errorf("command %q after %q got %q", arg, prefix, got)
			}
		}
	}
}

func TestVersionAndInvalidArguments(t *testing.T) {
	te := newCheckTestEnv(t)
	te.env.UserData = func() (string, error) {
		t.Fatal("unexpected config access")
		return "", nil
	}
	te.env.Version = "1.2.3"
	for _, alias := range []string{"--version", "-v", "-V", "version"} {
		te.stdout.Reset()
		if code := Run(te.env, []string{alias}); code != ExitOK || te.stdout.String() != "Kami 1.2.3\n" || te.stderr.Len() != 0 {
			t.Errorf("%s: %d, %q, %q", alias, code, te.stdout.String(), te.stderr.String())
		}
	}
	te.stdout.Reset()
	for _, args := range [][]string{
		{"--bad"}, {"-x"}, {"typo"}, {"help", "extra"}, {"--help", "foo"}, {"-h", "extra"}, {"version", "extra"},
		{"check", "--bad"}, {"check", "extra"}, {"check", "--verbose", "--json=bad"}, {"check", "--", "foo"},
	} {
		te.stderr.Reset()
		code := Run(te.env, args)
		msg := te.stderr.String()
		if code != ExitUsage || !strings.Contains(msg, args[len(args)-1]) || !strings.Contains(msg, "用法") || te.stdout.Len() != 0 {
			t.Errorf("%q: %d, %q", args, code, msg)
		}
	}
}

func TestCheckStopsBeforeRequest(t *testing.T) {
	for _, field := range []string{
		`"theme":""`, `"background":""`, `"font":""`, `"notesDir":""`,
		`"modes":[{"id":"ask","name":""}]`, `"modes":[{"id":"translate","prompt":""}]`,
		`"fontSize":0`, `"theme":null`, `"myLanguage":""`, `"modes":[{"id":"custom","name":" ","prompt":" " }]`, "\"myLanguage\":\"\xff\""} {
		te := newCheckTestEnv(t)
		data := strings.Replace(checkTestAuthNoneConfig, `"version": 1`, `"version": 1,`+field, 1)
		te.writeConfig(data)
		if code := te.runCheck("--json"); code != ExitUsage || te.client.count() != 0 || te.decodeJSON().Config == "" {
			t.Errorf("accepted %q: %d", field, code)
		}
		got, err := os.ReadFile(filepath.Join(te.dir, config.FileName))
		if err != nil || !bytes.Equal(got, []byte(data)) {
			t.Errorf("changed config: %v", err)
		}
	}
}

func TestCheckRedactsEveryOutput(t *testing.T) {
	const data = `{"version":1,"model":{
		"endpoint":"https://example.org/path-secret/v1?key=query-secret%2Bextra;foo=other-secret",
		"model":"model-path-secret","apiKey":"path-secret","format":"responses","auth":"none",
		"headers":{"Authorization":"Bearer stripped-secret","X-Api-Key":"  padded-secret  ","X-path-secret":"custom-header"},
		"body":{"path-secret":"private-body","store":true}
	}}`
	const echo = "path-secret stripped-secret padded-secret query-secret+extra other-secret custom-header private-body"
	for _, args := range [][]string{nil, {"--verbose"}, {"--json"}, {"--json", "--verbose"}} {
		for _, fail := range []bool{false, true} {
			te := newCheckTestEnv(t)
			te.writeConfig(data)
			want := ExitOK
			if fail {
				te.client.failWith("model-path-secret", &llm.Error{Kind: llm.KindConfig, Status: 401, Detail: echo})
				want = ExitCheckFailed
			} else {
				te.client.answer("model-path-secret", echo)
			}
			if code := te.runCheck(args...); code != want || !strings.Contains(te.stdout.String(), "model-••••") {
				t.Fatalf("%q failure=%v: unexpected check result %d", args, fail, code)
			}
			for _, secret := range strings.Fields(echo + " query-secret") {
				te.assertNoSecret(secret)
			}
			if slices.Contains(args, "--json") {
				got := te.decodeJSON()
				if got.Model != "model-••••" || fail && (got.Error == nil || got.Error.Status != 401 || got.Error.Kind != "config") {
					t.Error("unexpected JSON result")
				}
			}
			if te.client.request(0).Model.Model != "model-path-secret" {
				t.Error("redaction changed the request")
			}
		}
	}
}

func TestCheckLongReply(t *testing.T) {
	for _, args := range [][]string{nil, {"--json"}} {
		te := newCheckTestEnv(t)
		te.writeConfig(checkTestAuthNoneConfig)
		te.client.answer("local-model", strings.Repeat("译", 1000000))
		if code := te.runCheck(args...); code != ExitOK || te.stdout.Len() > 1000 {
			t.Fatalf("exit %d, output length %d", code, te.stdout.Len())
		}
		out := te.stdout.String()
		if len(args) > 0 {
			out = te.decodeJSON().Reply
		}
		if strings.Count(out, "译") != 200 || !strings.Contains(out, "共 1000000 个字符") {
			t.Error("missing character boundary or total length")
		}
	}
}

func TestCheckAdvice(t *testing.T) {
	for _, tc := range []struct {
		failure llm.Error
		want    string
	}{
		{llm.Error{Kind: llm.KindLocal}, "本机模型服务"},
		{llm.Error{Kind: llm.KindConfig, Status: 402}, "服务商账户余额"},
	} {
		te := newCheckTestEnv(t)
		te.writeConfig(checkTestAuthNoneConfig)
		te.client.failWith("local-model", &tc.failure)
		if te.runCheck() != ExitCheckFailed || !strings.Contains(te.stdout.String(), tc.want) {
			t.Errorf("missing %s", tc.want)
		}
	}
}

func TestCheckRedactsValidationError(t *testing.T) {
	for _, args := range [][]string{nil, {"--json"}} {
		te := newCheckTestEnv(t)
		te.writeConfig(`{"version":1,"model":{"endpoint":"https://example.org","format":"responses","model":"m","apiKey":" mispasted-value ","mispasted-value":true}}`)
		if te.runCheck(args...) != ExitUsage || te.client.count() != 0 {
			t.Fatal("did not stop at invalid field")
		}
		te.assertNoSecret("mispasted-value")
		if !strings.Contains(te.stderr.String()+te.stdout.String(), "未知字段") {
			t.Error("missing field diagnostic")
		}
	}
}

func TestCheckRedactsMixedEscapeCase(t *testing.T) {
	const query = "?q=DemoMarker%2Fsample%2bSuffix"
	const echo = "DemoMarker%2fsample%2BSuffix"
	for _, args := range [][]string{nil, {"--verbose"}, {"--json"}} {
		for _, fail := range []bool{false, true} {
			te := newCheckTestEnv(t)
			te.writeConfig(strings.Replace(checkTestAuthNoneConfig, "/completions", "/completions"+query, 1))
			want := ExitOK
			if fail {
				te.client.failWith("local-model", &llm.Error{Kind: llm.KindConfig, Status: 401, Detail: echo})
				want = ExitCheckFailed
			} else {
				te.client.answer("local-model", echo)
			}
			if code := te.runCheck(args...); code != want || !strings.Contains(te.stdout.String(), "••••") {
				t.Errorf("check %v failure=%v: exit %d, expected a masked response", args, fail, code)
			}
			te.assertNoSecret("DemoMarker")
			te.assertNoSecret("Suffix")
			if slices.Contains(args, "--json") {
				got := te.decodeJSON()
				if fail && (got.Error == nil || got.Error.Message != "••••") || !fail && got.Reply != "••••" {
					t.Error("JSON included a partial credential")
				}
			}
		}
	}
}
