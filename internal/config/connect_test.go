package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelTransaction(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	old := []byte(`{"version":1,"theme":"gruvbox","model":{"model":"m","endpoint":"https://a.test","format":"responses","apiKey":" foo\n","body":{"n":9007199254740993}}}`)
	if err := WriteFile(path, old); err != nil {
		t.Fatal(err)
	}
	s := NewStore(path, nil)
	m := s.Snapshot().Config.Model
	if m == nil || m.APIKey != "foo" {
		t.Fatal("key was not normalized")
	}
	draft := *m
	draft.Model = "new"
	after, _, err := s.WithModel(old, draft, false)
	if err != nil || !strings.Contains(string(after), "9007199254740993") {
		t.Fatal("precision lost", err)
	}
	if err := WriteFile(path, []byte(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(s.Replace(old, after), ErrChanged) {
		t.Fatal("stale write")
	}
	draft.APIKey = "a\r\nb"
	if _, _, err := s.WithModel(old, draft, false); err == nil {
		t.Fatal("accepted newline in key")
	}
}
func TestEndpointAndInstall(t *testing.T) {
	for _, base := range []string{"https://x.test", "https://x.test/v1/", "https://x.test/v1/chat/completions"} {
		if Endpoint(base, FormatChatCompletions, true) != "https://x.test/v1/chat/completions" {
			t.Fatal(base)
		}
	}
	if Endpoint("https://x.test/gw/v2?x=1", FormatResponses, true) != "https://x.test/gw/v2/responses?x=1" {
		t.Fatal("gateway prefix")
	}
	for _, f := range []string{"../../scripts/cask.sh", "../../mygo.json", "../../site/index.html", "../../README.md", "../../site/prompt.js"} {
		b, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(b), "15.2") {
			t.Fatal(f)
		}
		if strings.HasSuffix(f, "cask.sh") && (!strings.Contains(string(b), "depends_on macos: :sequoia") || !strings.Contains(string(b), `MacOS.version == :sequoia && MacOS.full_version < \"15.2\"`)) {
			t.Fatal("missing point version guard")
		}
	}
	if strings.Contains(installPrompt(t), "'~/") {
		t.Fatal("tilde inside single quotes")
	}
}
