package llm

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"slices"
	"testing"
	"time"

	"github.com/Umupa/Kami/internal/config"
)

func TestReuseAndHangingTail(t *testing.T) {
	for _, kind := range []string{"http1", "http2", "hang"} {
		t.Run(kind, func(t *testing.T) {
			srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if kind == "http2" && r.ProtoMajor != 2 {
					t.Error("missing HTTP/2")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
				w.(http.Flusher).Flush()
				if kind == "hang" {
					select {
					case <-r.Context().Done():
					case <-time.After(time.Second):
					}
				}
			}))
			if kind == "http2" {
				srv.EnableHTTP2 = true
				srv.StartTLS()
			} else {
				srv.Start()
			}
			defer srv.Close()
			client := HTTP{Client: srv.Client()}
			req := PingRequest(config.Model{Format: config.FormatChatCompletions, Endpoint: srv.URL, Model: "local", Auth: config.AuthNone}, "")
			reused := 0
			trace := httptrace.WithClientTrace(t.Context(), &httptrace.ClientTrace{GotConn: func(c httptrace.GotConnInfo) {
				if c.Reused {
					reused++
				}
			}})
			var times []time.Duration
			for range 100 {
				start := time.Now()
				if err := client.Stream(trace, req, func(string) {}); err != nil {
					t.Fatal(err)
				}
				times = append(times, time.Since(start))
			}
			slices.Sort(times)
			t.Logf("reused=%d of 99, full request p95=%v", reused, times[94])
			if kind != "hang" && reused < 97 {
				t.Error("connection reuse below 98%")
			}
		})
	}
}
