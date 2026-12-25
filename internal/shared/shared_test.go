package shared

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const id = "01a2a2fc-ec53-7ba4-a1f9-ff218c9d81e4"

func tree(text string) json.RawMessage {
	return json.RawMessage(`{"schemaVersion":1,"content":[{"type":"heading","attrs":{"id":"` + id + `","level":2},"content":[{"type":"text","text":"` + text + `"}]}]}`)
}

// wantError checks the whole error a client sees: code, message and details.
func wantError(t *testing.T, err error, code pipeline.Code, message string, details map[string]any) {
	t.Helper()
	var e *pipeline.Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v, want a pipeline.Error", err)
	}
	if e.Code != code || e.Message != message || !reflect.DeepEqual(e.Details, details) {
		t.Errorf("err = %s %q %v, want %s %q %v", e.Code, e.Message, e.Details, code, message, details)
	}
}

func TestErrors(t *testing.T) {
	wantError(t, Invalid("title", "title is over %d characters", 5), pipeline.CodeValidation,
		"title is over 5 characters", map[string]any{"reason": "title"})
	wantError(t, Conflict("name_taken", "%q is taken", "a"), pipeline.CodeConflict,
		`"a" is taken`, map[string]any{"reason": "name_taken"})
	wantError(t, NotFound("page"), pipeline.CodeNotFound, "page not found", nil)
	wantError(t, IDTaken(), pipeline.CodeConflict, "the id names another item", map[string]any{"reason": "id_taken"})
}

func TestCheckID(t *testing.T) {
	if err := CheckID("pageId", id); err != nil {
		t.Errorf("CheckID(%q) = %v", id, err)
	}
	for name, s := range map[string]string{
		"empty":         "",
		"uppercase":     strings.ToUpper(id),
		"version 4":     "01a2a2fc-ec53-4ba4-a1f9-ff218c9d81e4",
		"wrong variant": "01a2a2fc-ec53-7ba4-c1f9-ff218c9d81e4",
		"no dashes":     strings.ReplaceAll(id, "-", ""),
		"braces":        "{" + id + "}",
		"urn":           "urn:uuid:" + id,
		"trailing":      id + " ",
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, CheckID("pageId", s), pipeline.CodeValidation,
				"pageId must be a lowercase UUIDv7", map[string]any{"reason": "pageId"})
		})
	}
}

func TestAbsent(t *testing.T) {
	for raw, want := range map[string]bool{"": true, " ": true, "null": true, " null\n": true, `""`: false, "{}": false, "0": false} {
		if got := Absent(json.RawMessage(raw)); got != want {
			t.Errorf("Absent(%q) = %v, want %v", raw, got, want)
		}
	}
}

func TestInvisible(t *testing.T) {
	if got := strings.TrimFunc("\u200b \tname\ufeff\n", Invisible); got != "name" {
		t.Errorf("trimmed = %q", got)
	}
}

func TestCanonicalContent(t *testing.T) {
	b, err := CanonicalContent(tree("Goal"), 1<<10)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := CanonicalContent(b, len(b)); err != nil || string(again) != string(b) {
		t.Errorf("at the limit = %s, %v, want the same tree", again, err)
	}
	_, err = CanonicalContent(b, 10)
	wantError(t, err, pipeline.CodeTooLarge, "content is over 10 bytes", nil)

	_, err = CanonicalContent(json.RawMessage(`{"schemaVersion":1,"content":[{"type":"nope"}]}`), 1<<10)
	var e *pipeline.Error
	if !errors.As(err, &e) || e.Code != pipeline.CodeValidation || !strings.HasPrefix(e.Message, "content: ") ||
		e.Details["reason"] != "content" || e.Details["path"] == "" {
		t.Errorf("invalid tree: err = %#v", err)
	}
}

func TestToMarkdown(t *testing.T) {
	if md, err := ToMarkdown(tree("Goal")); err != nil || md != "## Goal\n" {
		t.Errorf("ToMarkdown = %q, %v", md, err)
	}
}

func TestSectionDetails(t *testing.T) {
	got, err := SectionDetails(tree("Goal"), 3, "goal")
	if err != nil {
		t.Fatal(err)
	}
	if got["contentRevision"] != int64(3) || got["markdown"] != "## Goal\n" || got["section"] == nil {
		t.Errorf("section found: %v", got)
	}
	got, err = SectionDetails(tree("Goal"), 3, "Gone")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["section"]; ok || got["contentRevision"] != int64(3) || got["markdown"] != "## Goal\n" {
		t.Errorf("section gone: %v", got)
	}
}

// A large tree waits for validation capacity; giving up is its result.
func TestPreparedJSONLargeTreeWaitsForCapacity(t *testing.T) {
	large := tree(strings.Repeat("x", doc.LargeDocumentBytes))
	for range 4 {
		release, err := doc.AcquireValidation(context.Background(), len(large))
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var p PreparedJSON
	p.Prepare(ctx, large)
	if got, err := p.Canonical(large); got != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("large tree without capacity = %d bytes, %v", len(got), err)
	}
	var small PreparedJSON
	small.Prepare(ctx, tree("Goal"))
	if _, err := small.Canonical(nil); err != nil {
		t.Errorf("small tree = %v", err)
	}
}

func TestPreparedJSON(t *testing.T) {
	var p PreparedJSON
	p.Prepare(context.Background(), json.RawMessage("null"))
	if p.Done {
		t.Error("an absent tree was prepared")
	}
	raw := tree("Goal")
	want, err := CanonicalContent(raw, MaxContentBytes)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := p.Canonical(raw); err != nil || string(got) != string(want) {
		t.Errorf("unprepared = %s, %v, want %s", got, err, want)
	}
	p.Prepare(context.Background(), raw)
	if got, err := p.Canonical(nil); !p.Done || err != nil || string(got) != string(want) {
		t.Errorf("prepared = %s, %v, want %s", got, err, want)
	}
	p.Prepare(context.Background(), tree(strings.Repeat("x", MaxContentBytes)))
	_, err = p.Canonical(nil)
	wantError(t, err, pipeline.CodeTooLarge, "content is over 2097152 bytes", nil)
}
