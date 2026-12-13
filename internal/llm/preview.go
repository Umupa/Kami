package llm

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/Umupa/Kami/internal/config"
)

// Preview returns the headers and body Stream would send for req, with the
// key masked, for diagnostics.
func Preview(req Request) (http.Header, []byte, error) {
	f, ok := formats[req.Model.Format]
	if !ok {
		return nil, nil, &Error{Kind: KindConfig, Detail: redact("unsupported format "+string(req.Model.Format), req.Model, req.Key)}
	}
	safe := newRedactor(req.Model, req.Key)
	req.Model.Model = safe(req.Model.Model)
	req.System = safe(req.System)
	req.Messages = slices.Clone(req.Messages)
	for i := range req.Messages {
		req.Messages[i].Content = safe(req.Messages[i].Content)
	}
	body := f.body(req)
	for k := range req.Model.Body {
		body[safe(k)] = hidden
	}
	if req.Model.Format == config.FormatResponses {
		body["store"] = false
	}
	data, err := json.MarshalIndent(body, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	h.Set("Accept", "text/event-stream")
	f.headers(h)
	setAuth(h, req.Model.Auth, hidden)
	for k := range req.Model.Headers {
		h.Set(safe(k), hidden)
	}
	headers := make(http.Header, len(h))
	for k := range h {
		headers.Set(safe(k), safe(h.Get(k)))
	}
	return headers, data, nil
}
