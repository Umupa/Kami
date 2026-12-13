package llm

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Umupa/Kami/internal/config"
)

func loopback(u *url.URL) bool {
	return strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
}

// SafeEndpoint excludes both userinfo and queries from diagnostics.
func SafeEndpoint(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.ForceQuery = false
	u.Fragment = ""
	return u.String()
}

type Choice struct{ ID, Source, Endpoint string }

// Models queries a single explicit endpoint. Loopback requests bypass proxies and
// discovery sends neither credentials nor user text.
func Models(ctx context.Context, endpoint string, auth config.Auth, key string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, &Error{Kind: KindConfig}
	}
	if !loopback(req.URL) && req.URL.Scheme != "https" {
		return nil, &Error{Kind: KindTLS}
	}
	if auth == config.AuthXAPIKey {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	setAuth(req.Header, auth, strings.TrimSpace(key))
	resp, err := defaultClient.Do(req)
	if err != nil {
		if loopback(req.URL) {
			return nil, &Error{Kind: KindLocal}
		}
		return nil, transportError(ctx, err, req.URL, config.Model{Endpoint: endpoint}, key)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, statusError(resp.StatusCode, "")
	}
	var body struct {
		Data   []struct{ ID string }
		Models []struct{ Name string }
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 || json.Unmarshal(data, &body) != nil {
		return nil, &Error{Kind: KindConfig}
	}
	var ids []string
	add := func(id string) {
		if id != "" && len(id) <= 256 && !strings.ContainsAny(id, "\n\r\t") {
			ids = append(ids, id)
		}
	}
	for _, m := range body.Data {
		add(m.ID)
	}
	for _, m := range body.Models {
		add(m.Name)
	}
	return ids, nil
}

func Discover(ctx context.Context, gateway bool) ([]Choice, error) {
	type probe struct{ label, origin, path string }
	services := []probe{{"Ollama", "http://127.0.0.1:11434", "/api/tags"}, {"LM Studio", "http://127.0.0.1:1234", "/v1/models"}}
	if gateway {
		services = []probe{{"magpie", "http://127.0.0.1:3425", "/v1/models"}}
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	type result struct {
		ids []string
		err error
	}
	results := make([]chan result, len(services))
	for i, s := range services {
		ch := make(chan result, 1)
		results[i] = ch
		go func() { ids, err := Models(ctx, s.origin+s.path, config.AuthNone, ""); ch <- result{ids, err} }()
	}
	var choices []Choice
	var failure error
	available := false
	for i, s := range services {
		r := <-results[i]
		if r.err != nil {
			if le, ok := r.err.(*Error); failure == nil || !ok || le.Kind != KindLocal {
				failure = r.err
			}
			continue
		}
		available = true
		for _, id := range r.ids {
			choices = append(choices, Choice{id, s.label, s.origin + "/v1/chat/completions"})
		}
	}
	if available {
		return choices, nil
	}
	return nil, failure
}
