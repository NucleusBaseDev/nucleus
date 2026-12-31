package shared_test

import (
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func TestCleanAgent(t *testing.T) {
	long := strings.Repeat("\u00e9", shared.MaxAgentLen)
	for name, c := range map[string]struct{ in, want string }{
		"plain":             {"Claude Code on MACHINE-A", "Claude Code on MACHINE-A"},
		"spaces around":     {"  a b ", "a b"},
		"control and marks": {"a\r\n\x00b\u202ec\u2028d\xff", "abcd"},
		"only those":        {" \t\u200b ", ""},
		"at the limit":      {long, long},
		"over the limit":    {long + "x", long},
	} {
		t.Run(name, func(t *testing.T) {
			if got := shared.CleanAgent(c.in); got != c.want {
				t.Errorf("CleanAgent(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}
