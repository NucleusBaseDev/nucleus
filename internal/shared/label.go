package shared

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxAgentLen caps an agent's identifier, in characters.
const MaxAgentLen = 200

// CleanAgent is an identifier as it is stored and compared.
func CleanAgent(s string) string { return CleanLabel(s, MaxAgentLen) }

// CleanLabel makes a self-reported name safe to store and show: control and
// format characters (and line separators) are removed, the rest trimmed and
// cut to limit characters.
func CleanLabel(s string, limit int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return r
	}, s))
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit]))
	}
	return s
}
