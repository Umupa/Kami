package app

import (
	"context"
	"golang.org/x/net/http/httpproxy"
	"net/http"
	"net/url"
	"testing"
)

func TestProxyPriority(t *testing.T) {
	selector := proxySelector(&httpproxy.Config{HTTPSProxy: "http://env:8080", NoProxy: "corp.test"}, func(context.Context, *url.URL) (*url.URL, error) { return url.Parse("socks5://system:1080") })
	for dest, want := range map[string]string{"http://corp.test": "", "http://localhost:1234": "", "https://127.0.0.1:3425": "", "https://[::1]": "", "https://model.test": "env:8080", "http://model.test": "system:1080"} {
		r, _ := http.NewRequest("GET", dest, nil)
		got, err := selector(r)
		if err != nil || got == nil && want != "" || got != nil && got.Host != want {
			t.Errorf("%s -> %v %v", dest, got, err)
		}
	}
}
func TestTemporaryLocation(t *testing.T) {
	for path, want := range map[string]bool{"/Volumes/Kami/Kami.app": true, "/Users/me/Downloads/Kami.app": false, "/private/var/x/AppTranslocation/id": true} {
		if temporaryBundle(path) != want {
			t.Fatal(path)
		}
	}
}
