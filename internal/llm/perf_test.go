package llm

import (
	"context"
	"fmt"
	"github.com/Umupa/Kami/internal/config"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"testing"
)

func BenchmarkSSE(b *testing.B) {
	stream := strings.Repeat("data: {\"choices\":[{\"delta\":{\"content\":\"test\"}}]}\n\n", 5120)
	f := chatCompletions{}
	for b.Loop() {
		n := 0
		err := readEvents(strings.NewReader(stream), func(name string, data []byte) error {
			_, err := f.event(name, data, func(s string) { n += len(s) })
			return err
		})
		if err != nil || n != 20480 {
			b.Fatal(n, err)
		}
	}
}
func BenchmarkHTTPReuse(b *testing.B) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n")
		w.(http.Flusher).Flush()
	}))
	defer server.Close()
	req := PingRequest(config.Model{Format: config.FormatChatCompletions, Endpoint: server.URL, Model: "example", Auth: config.AuthNone}, "")
	n := 0
	ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{GotConn: func(i httptrace.GotConnInfo) {
		if i.Reused {
			n++
		}
	}})
	h := HTTP{Client: server.Client()}
	for b.Loop() {
		if err := h.Stream(ctx, req, func(string) {}); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(100*float64(n)/float64(b.N), "reuse%")
}
