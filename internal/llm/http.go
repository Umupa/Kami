package llm

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Umupa/Kami/internal/config"
)

// Timeouts of a request. A reply may take long to finish, but never goes
// quiet for long: reasoning models send keep-alives while they think.
const (
	connectTimeout = 15 * time.Second
	headerTimeout  = 90 * time.Second
	idleTimeout    = 90 * time.Second
)

// format is one wire format: the request body it sends and the stream events
// it reads.
type format interface {
	// body returns the request body before the model's extra body is merged
	// into it.
	body(req Request) map[string]any
	// headers adds the headers the format needs, before the model's own.
	headers(h http.Header)
	// event reads one server-sent event, calling onText with the text it
	// carries. done reports the end of the reply.
	event(name string, data []byte, onText func(string)) (done bool, err error)
}

var formats = map[config.Format]format{
	config.FormatChatCompletions:   chatCompletions{},
	config.FormatResponses:         responses{},
	config.FormatAnthropicMessages: anthropicMessages{},
}

// HTTP streams completions over HTTP in every format.
type HTTP struct {
	// Client sends the requests; nil uses one with the timeouts above.
	Client *http.Client
}

// ConfigureProxy is called only at process startup.
func ConfigureProxy(proxy func(*http.Request) (*url.URL, error)) {
	defaultClient.Transport.(*http.Transport).Proxy = proxy
}

func rejectRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

var defaultClient = &http.Client{CheckRedirect: rejectRedirect, Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: connectTimeout}).DialContext,
	TLSHandshakeTimeout:   connectTimeout,
	ResponseHeaderTimeout: headerTimeout,
	ForceAttemptHTTP2:     true,
	IdleConnTimeout:       90 * time.Second,
}}

func (h HTTP) Stream(ctx context.Context, req Request, onText func(string)) error {
	f, ok := formats[req.Model.Format]
	if !ok {
		return &Error{Kind: KindConfig, Detail: redact(fmt.Sprintf("unsupported format %q", req.Model.Format), req.Model, req.Key)}
	}
	body := f.body(req)
	mergeBody(body, req.Model.Body)
	if req.Model.Format == config.FormatResponses {
		body["store"] = false
	}
	data, err := json.Marshal(body)
	if err != nil {
		return &Error{Kind: KindConfig, Detail: redact("request body: "+err.Error(), req.Model, req.Key), Err: err}
	}

	// The stream is cancelled when it goes quiet for idleTimeout.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	idle := time.AfterFunc(idleTimeout, func() { cancel(errIdle) })
	defer idle.Stop()

	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, req.Model.Endpoint, bytes.NewReader(data))
	if err != nil {
		return &Error{Kind: KindConfig, Detail: redact("endpoint: "+err.Error(), req.Model, req.Key), Err: err}
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "text/event-stream")
	f.headers(hr.Header)
	setAuth(hr.Header, req.Model.Auth, req.Key)
	for k, v := range req.Model.Headers {
		hr.Header.Set(k, v)
	}

	client := h.Client
	if client == nil {
		client = defaultClient
	}
	resp, err := client.Do(hr)
	if err != nil {
		return transportError(ctx, err, hr.URL, req.Model, req.Key)
	}
	defer resp.Body.Close()
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") {
		const advice = "服务返回了 HTML 网页，请检查端点路径是否正确，或是否需要先在代理登录页登录。"
		if resp.StatusCode/100 != 2 {
			return statusError(resp.StatusCode, advice)
		}
		return &Error{Kind: KindConfig, Status: resp.StatusCode, Detail: advice}
	}
	if resp.StatusCode/100 != 2 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return statusError(resp.StatusCode, redact(string(detail), req.Model, req.Key))
	}

	if strings.Contains(ct, "application/json") {
		return &Error{Kind: KindConfig, Status: resp.StatusCode, Detail: "expected a stream of server-sent events"}
	}
	hasText := false
	emit := func(s string) {
		if strings.TrimSpace(s) != "" {
			hasText = true
		}
		onText(s)
	}
	done := false
	err = readEvents(resp.Body, func(name string, data []byte) error {
		idle.Reset(idleTimeout)
		d, err := f.event(name, data, emit)
		done = done || d
		if d {
			return errStop
		}
		return err
	})
	if (err == nil || errors.Is(err, errStop)) && !hasText {
		return &Error{Kind: KindConfig, Status: resp.StatusCode, Detail: "the service answered with no text"}
	}
	switch {
	case errors.Is(err, errStop) || err == nil && done:
		return nil
	case err == nil:
		// Some services end the stream without a final event.
		return nil
	case ctx.Err() != nil:
		return transportError(ctx, err, hr.URL, req.Model, req.Key)
	}
	var le *Error
	if errors.As(err, &le) {
		le.Detail = redact(le.Detail, req.Model, req.Key)
		return le
	}
	return &Error{Kind: KindUnknown, Detail: redact(err.Error(), req.Model, req.Key), Err: err}
}

var (
	errIdle = errors.New("the stream went quiet")
	errStop = errors.New("stop reading")
)

// setAuth puts the key in the header auth names.
func setAuth(h http.Header, auth config.Auth, key string) {
	if key == "" {
		return
	}
	switch auth {
	case config.AuthBearer:
		h.Set("Authorization", "Bearer "+key)
	case config.AuthXAPIKey:
		h.Set("X-Api-Key", key)
	case config.AuthAPIKey:
		h.Set("Api-Key", key)
	}
}

// mergeBody merges extra into body level by level; a null value removes the
// key, so that the configuration can drop what the app sends.
func mergeBody(body, extra map[string]any) {
	for k, v := range extra {
		if v == nil {
			delete(body, k)
			continue
		}
		if sub, ok := v.(map[string]any); ok {
			cur, _ := body[k].(map[string]any)
			if cur == nil {
				cur = make(map[string]any)
				body[k] = cur
			}
			mergeBody(cur, sub)
			continue
		}
		body[k] = v
	}
}

// Event bytes are valid until fn returns. Most events fit in a single
// buffered line followed by a blank line, so they need no second buffer.
func readEvents(r io.Reader, fn func(name string, data []byte) error) error {
	const limit = 16 << 20
	br := bufio.NewReader(r)
	var name string
	var data, part []byte
	first, hasData := true, false
	for {
		line, err := br.ReadSlice('\n')
		if len(line)+len(part) > limit+2 {
			return errors.New("SSE line too long")
		}
		if err == bufio.ErrBufferFull {
			part = append(part, line...)
			continue
		}
		if err != nil && err != io.EOF {
			return err
		}
		if len(part) > 0 {
			line = append(part, line...)
			part = nil
		}
		line = bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
		if len(line) > limit {
			return errors.New("SSE line too long")
		}
		if first {
			line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
			first = false
		}
		switch {
		case len(line) == 0:
			if hasData {
				if e := fn(name, data); e != nil {
					return e
				}
			}
			name, hasData, data = "", false, data[:0]
		case line[0] == ':':
			if e := fn("", nil); e != nil && !errors.Is(e, errStop) {
				return e
			}
		default:
			field, value, _ := bytes.Cut(line, []byte(":"))
			value = bytes.TrimPrefix(value, []byte(" "))
			switch string(field) {
			case "event":
				name = string(value)
			case "data":
				if !hasData && br.Buffered() > 0 {
					next, _ := br.Peek(min(2, br.Buffered()))
					if next[0] == '\n' || bytes.Equal(next, []byte("\r\n")) {
						if e := fn(name, value); e != nil {
							return e
						}
						name = ""
						continue
					}
				}
				if hasData {
					data = append(data, '\n')
				}
				if len(data)+len(value) > limit {
					return errors.New("SSE event too long")
				}
				hasData = true
				data = append(data, value...)
			}
		}
		if err == io.EOF {
			if hasData {
				return fn(name, data)
			}
			return nil
		}
	}
}

// transportError classifies a failure to reach the service or to read its
// reply.
func transportError(ctx context.Context, err error, endpoint *url.URL, m config.Model, key string) error {
	local := loopback(endpoint)
	if local && (errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(context.Cause(ctx), errIdle)) {
		return &Error{Kind: KindLocal, Detail: "本机模型服务响应超时。", Err: context.Cause(ctx)}
	}
	if errors.Is(context.Cause(ctx), errIdle) {
		return &Error{Kind: KindTimeout, Detail: errIdle.Error(), Err: err}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	detail := redact(err.Error(), m, key)
	var (
		dnsErr  *net.DNSError
		opErr   *net.OpError
		netErr  net.Error
		certErr *tls.CertificateVerificationError
		unkAuth x509.UnknownAuthorityError
		hostErr x509.HostnameError
		recErr  tls.RecordHeaderError
		alert   tls.AlertError
	)
	switch {
	case !local && strings.Contains(err.Error(), "proxy"):
		return &Error{Kind: KindProxy, Detail: detail, Err: err}
	case errors.As(err, &certErr), errors.As(err, &unkAuth), errors.As(err, &hostErr),
		errors.As(err, &recErr), errors.As(err, &alert):
		return &Error{Kind: KindTLS, Detail: detail, Err: err}
	case local && (errors.As(err, &opErr) || errors.As(err, &dnsErr) || errors.As(err, &netErr) && netErr.Timeout()):
		return &Error{Kind: KindLocal, Detail: detail, Err: err}
	case errors.As(err, &netErr) && netErr.Timeout():
		return &Error{Kind: KindTimeout, Detail: detail, Err: err}
	case errors.As(err, &dnsErr), errors.As(err, &opErr):
		return &Error{Kind: KindOffline, Detail: detail, Err: err}
	}
	return &Error{Kind: KindUnknown, Detail: detail, Err: err}
}

// statusError classifies an HTTP error response.
func statusError(status int, detail string) *Error {
	e := &Error{Kind: KindUnknown, Status: status, Detail: detail}
	switch {
	case status == 402 || status == 405 || status >= 300 && status < 400:
		e.Kind = KindConfig
	case status == 407:
		e.Kind = KindProxy
	case status >= 500 && status != 504:
		e.Kind = KindService
	case status == http.StatusTooManyRequests:
		e.Kind = KindLimited
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		e.Kind = KindTimeout
	case status == http.StatusRequestEntityTooLarge || tooLong(detail):
		e.Kind = KindTooLong
	case status == http.StatusUnauthorized, status == http.StatusForbidden,
		status == http.StatusNotFound, status == http.StatusBadRequest,
		status == http.StatusUnprocessableEntity:
		e.Kind = KindConfig
	}
	return e
}

// tooLong reports whether a service's error says the request is longer than
// the model takes.
func tooLong(detail string) bool {
	d := strings.ToLower(detail)
	for _, s := range []string{"context_length_exceeded", "context length", "maximum context", "too many tokens", "prompt is too long", "input is too long"} {
		if strings.Contains(d, s) {
			return true
		}
	}
	return false
}
