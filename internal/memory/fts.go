package memory

import (
	"strings"
	"unicode"
)

func ftsQuery(q string) string {
	q = strings.TrimSpace(q)
	if utf8Len := len([]rune(q)); utf8Len > maxQuery {
		q = string([]rune(q)[:maxQuery])
	}
	var tokens []string
	var b strings.Builder
	flush := func() {
		t := strings.TrimSpace(b.String())
		b.Reset()
		if t == "" {
			return
		}
		t = strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
				return r
			}
			return -1
		}, t)
		if t == "" {
			return
		}
		tokens = append(tokens, `"`+t+`"`)
	}
	for _, r := range q {
		if unicode.IsSpace(r) {
			flush()
			continue
		}
		b.WriteRune(r)
	}
	flush()
	return strings.Join(tokens, " AND ")
}
