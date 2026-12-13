package app

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpproxy"

	"github.com/Umupa/Kami/internal/llm"
	"github.com/Umupa/Kami/internal/macos"
)

// ConfigureNetwork runs once before the updater or either model client starts.
func ConfigureNetwork() {
	proxy := proxySelector(httpproxy.FromEnvironment(), macos.SystemProxy)
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = proxy
	http.DefaultTransport = transport
	llm.ConfigureProxy(proxy)
}

func proxySelector(env *httpproxy.Config, system func(context.Context, *url.URL) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	// A placeholder proxy lets httpproxy evaluate NO_PROXY even when no
	// environment proxy was configured for this scheme.
	cfg := *env
	if cfg.HTTPProxy == "" {
		cfg.HTTPProxy = "http://unused.invalid"
	}
	if cfg.HTTPSProxy == "" {
		cfg.HTTPSProxy = "http://unused.invalid"
	}
	cfg.CGI = false
	choose, fromEnv := cfg.ProxyFunc(), env.ProxyFunc()
	return func(r *http.Request) (*url.URL, error) {
		u := r.URL
		if strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), "localhost") {
			return nil, nil
		}
		route, err := choose(u)
		if err != nil || route == nil {
			return nil, err
		}
		if u.Scheme == "http" && env.HTTPProxy != "" || u.Scheme == "https" && env.HTTPSProxy != "" {
			return fromEnv(u)
		}
		return system(r.Context(), u)
	}
}
