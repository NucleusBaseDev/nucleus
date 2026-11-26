package doc

import (
	"encoding/json"
	"os"
	"testing"
)

// testdata/urlrules.json pins the URL, id and language rules; the editor's
// TypeScript copies (web/src/editor/schema/model.ts) read the same file in
// model.test.ts, so the two implementations cannot drift apart.
func TestSharedRuleVectors(t *testing.T) {
	data, err := os.ReadFile("../../testdata/urlrules.json")
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	rules := map[string]func(string) bool{
		"safeURL":  safeURL,
		"videoURL": IsVideoURL,
		"uuid":     isCanonicalUUID,
		"blockId":  IsBlockID,
		"language": languageRe.MatchString,
	}
	for name, fn := range rules {
		var c struct{ Accept, Reject []string }
		if err := json.Unmarshal(v[name], &c); err != nil || len(c.Accept) == 0 || len(c.Reject) == 0 {
			t.Fatalf("%s: missing vectors (%v)", name, err)
		}
		for _, s := range c.Accept {
			if !fn(s) {
				t.Errorf("%s should accept %q", name, s)
			}
		}
		for _, s := range c.Reject {
			if fn(s) {
				t.Errorf("%s should reject %q", name, s)
			}
		}
	}
}
