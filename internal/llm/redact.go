package llm

import (
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Umupa/Kami/internal/config"
)

const hidden = "••••"

// Redact masks model credentials and data a service may echo in diagnostics.
func Redact(s string, m config.Model) string {
	return redact(s, m, "")
}

func redact(s string, m config.Model, key string) string {
	if s == "" {
		return s
	}
	return newRedactor(m, key)(s)
}

func newRedactor(m config.Model, key string) func(string) string {
	values := secrets{}
	values.variants(key)
	values.variants(m.APIKey)
	if trimmed := strings.TrimSpace(m.APIKey); trimmed != m.APIKey {
		values.variants(trimmed)
	}
	for _, v := range m.Headers {
		values.variants(v)
		v = strings.TrimSpace(v)
		values.variants(v)
		if i := strings.IndexFunc(v, unicode.IsSpace); i > 0 {
			if credential := strings.TrimSpace(v[i:]); len(credential) >= 4 {
				values.variants(credential)
			}
		}
	}
	if u, err := url.Parse(m.Endpoint); err == nil && u.RawQuery != "" {
		values.query(u.RawQuery)
	}
	values.body(m.Body)

	// Match the longest value at each position. Masking a short prefix
	// first can leave the rest of a token visible.
	keys := slices.Collect(maps.Keys(values))
	slices.SortFunc(keys, func(a, b string) int { return len(b) - len(a) })
	if len(keys) == 0 {
		return func(s string) string { return s }
	}
	var prefixes [256][]secretPattern
	for _, k := range keys {
		p := secretPattern{value: k, escapes: percentEscape.FindAllStringIndex(k, -1)}
		prefixes[k[0]] = append(prefixes[k[0]], p)
	}
	return func(s string) string {
		var out strings.Builder
		start := 0
		for i := 0; i < len(s); i++ {
			for _, p := range prefixes[s[i]] {
				if p.matchesPrefix(s[i:]) {
					out.WriteString(s[start:i])
					out.WriteString(hidden)
					start = i + len(p.value)
					i = start - 1
					break
				}
			}
		}
		if start == 0 {
			return s
		}
		out.WriteString(s[start:])
		return out.String()
	}
}

var percentEscape = regexp.MustCompile(`%[0-9a-fA-F]{2}`)

// Compare only the escapes case-insensitively. Enumerating their possible
// spellings would grow exponentially with the number of escaped bytes.
type secretPattern struct {
	value   string
	escapes [][]int
}

func (p secretPattern) matchesPrefix(s string) bool {
	if len(s) < len(p.value) {
		return false
	}
	start := 0
	for _, span := range p.escapes {
		a, b := span[0], span[1]
		if s[start:a] != p.value[start:a] || !strings.EqualFold(s[a:b], p.value[a:b]) {
			return false
		}
		start = b
	}
	return s[start:len(p.value)] == p.value[start:]
}

type secrets map[string]struct{}

func (v secrets) add(s string) {
	if s == "" {
		return
	}
	v[s] = struct{}{}
	// Service errors may contain JSON strings with escaped punctuation.
	if strings.ContainsAny(s, "\"\\<>&\n\t\r") {
		b, _ := json.Marshal(s)
		v[string(b[1:len(b)-1])] = struct{}{}
	}
}

func (v secrets) variants(s string) {
	if s == "" {
		return
	}
	v.escaped(s)
	if query, err := url.QueryUnescape(s); err == nil && query != s {
		v.escaped(query)
	}
	if path, err := url.PathUnescape(s); err == nil && path != s {
		v.escaped(path)
	}
}

func (v secrets) escaped(s string) {
	v.add(s)
	v.add(url.QueryEscape(s))
	v.add(url.PathEscape(s))
}

func (v secrets) query(raw string) {
	v.add(raw)
	// URL.Query drops semicolon-separated fields and turns '+' into a
	// space. Gateways may instead echo the original bytes or one part.
	for field := range strings.FieldsFuncSeq(raw, func(r rune) bool { return r == '&' || r == ';' }) {
		_, value, ok := strings.Cut(field, "=")
		if !ok {
			value = field
		}
		v.variants(value)
		decoded, _ := url.PathUnescape(value)
		for _, form := range []string{value, decoded} {
			for part := range strings.FieldsFuncSeq(form, func(r rune) bool {
				return r == '+' || r == ';' || r == '&' || unicode.IsSpace(r)
			}) {
				if len(part) >= 3 && part != form {
					v.variants(part)
				}
			}
		}
	}
}

func (v secrets) body(value any) {
	switch x := value.(type) {
	case string:
		v.add(x)
	case []any:
		for _, item := range x {
			v.body(item)
		}
	case map[string]any:
		for _, item := range x {
			v.body(item)
		}
	}
}
