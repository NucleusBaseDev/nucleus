package issues

import (
	"context"
	"fmt"
	"strings"
)

// KeyLookup finds the live issue with the PREFIX-N key.
type KeyLookup interface {
	IssueIDByKey(ctx context.Context, key string) (string, bool, error)
}

// ValidPrefix reports whether s is a key prefix: 2 to 10 characters of
// uppercase A–Z and 0–9, starting with a letter.
func ValidPrefix(s string) bool {
	if len(s) < 2 || len(s) > 10 || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// IssueKey is the display key PREFIX-N.
func IssueKey(prefix string, number int64) string { return fmt.Sprintf("%s-%d", prefix, number) }

// ParseKey splits a PREFIX-N key, case-insensitively; the prefix comes back
// uppercase.
func ParseKey(key string) (prefix string, number int64, ok bool) {
	p, n, found := strings.Cut(strings.ToUpper(strings.TrimSpace(key)), "-")
	if !found || !ValidPrefix(p) || n == "" || len(n) > 18 || n[0] == '0' {
		return "", 0, false
	}
	for _, c := range n {
		if c < '0' || c > '9' {
			return "", 0, false
		}
		number = number*10 + int64(c-'0')
	}
	return p, number, true
}
