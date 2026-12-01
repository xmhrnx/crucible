package dglprog

import (
	"regexp"
	"strings"
)

// splitTop splits s at top-level separators: commas outside brackets and
// strings.
func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	inStr := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inStr:
			if c == '\\' {
				i++
			} else if c == '"' {
				inStr = false
			}
		case c == '"':
			inStr = true
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
		case c == ',' && depth == 0:
			out = append(out, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	if rest := strings.TrimSpace(s[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

// call splits "fn(a, b = c)" into the function name and its arguments.
func call(expr string) (fn string, args []string, ok bool) {
	expr = strings.TrimSpace(expr)
	open := strings.IndexByte(expr, '(')
	if open <= 0 || !strings.HasSuffix(expr, ")") {
		return "", nil, false
	}
	return expr[:open], splitTop(expr[open+1 : len(expr)-1]), true
}

// named splits "key = value"; positional arguments give ok false.
func named(arg string) (key, value string, ok bool) {
	k, v, found := strings.Cut(arg, "=")
	if !found || strings.ContainsAny(k, "\"([{") {
		return "", "", false
	}
	return strings.TrimSpace(k), strings.TrimSpace(v), true
}

var (
	numberRe = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?([eE][-+]?[0-9]+)?$`)
	stringRe = regexp.MustCompile(`^"(\\.|[^"\\])*"$`)
)

// isLiteral reports a value that doesn't refer to anything in main's
// scope: a number, string, boolean, or a list or dict of them.
func isLiteral(v string) bool {
	v = strings.TrimSpace(v)
	switch {
	case v == "true" || v == "false" || numberRe.MatchString(v) || stringRe.MatchString(v):
		return true
	case strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]"):
		for _, x := range splitTop(v[1 : len(v)-1]) {
			if !isLiteral(x) {
				return false
			}
		}
		return true
	case strings.HasPrefix(v, "{") && strings.HasSuffix(v, "}"):
		for _, x := range splitTop(v[1 : len(v)-1]) {
			_, val, ok := named(x)
			if !ok || !isLiteral(val) {
				return false
			}
		}
		return true
	}
	return false
}

// literalOptions keeps the named arguments with literal values, as
// ", key = value" text ready to append to a call. Options that point at
// main's tensors (concat = inpaint_condition, ref_latents = […]) only fit
// the full image and are left out of crops.
func literalOptions(args []string, skip ...string) string {
	var b strings.Builder
	for _, a := range args {
		k, v, ok := named(a)
		if !ok || !isLiteral(v) || contains(skip, k) {
			continue
		}
		b.WriteString(", " + k + " = " + v)
	}
	return b.String()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// quote renders a DGL string literal (JSON escaping).
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte("0123456789abcdef"[r>>4])
				b.WriteByte("0123456789abcdef"[r&15])
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
