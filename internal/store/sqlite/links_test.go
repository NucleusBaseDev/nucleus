package sqlite

import (
	"fmt"
	"testing"
)

func TestGroupFingerprintEncodingCompatibility(t *testing.T) {
	for _, tc := range []struct {
		kind, id, block, at, linkID string
		content, explicit           bool
	}{
		{"page", "page-id", "", "2026-11-01T00:00:00.000000000Z", "link-id", true, false},
		{"quoted\"\\", "line\nbreak", "\x00", "雪", "", false, true},
		{"", "", "", "", "", false, false},
	} {
		want := fmt.Sprintf("%q %q %q %q %t %t %q\n", tc.kind, tc.id, tc.block, tc.at, tc.content, tc.explicit, tc.linkID)
		got := string(appendGroupFingerprint(nil, tc.kind, tc.id, tc.block, tc.at, tc.content, tc.explicit, tc.linkID))
		if got != want {
			t.Errorf("encoding = %q, want %q", got, want)
		}
	}
}
