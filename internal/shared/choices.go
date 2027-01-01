package shared

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// choicesDigest is doc.ChoicesDigest of a stored tree, "" for one without a
// choice list.
func choicesDigest(content json.RawMessage) (string, error) {
	if !bytes.Contains(content, []byte(`"choice"`)) {
		return "", nil
	}
	var d doc.Doc
	if err := json.Unmarshal(content, &d); err != nil {
		return "", fmt.Errorf("reading choice lists: %w", err)
	}
	return doc.ChoicesDigest(&d), nil
}

// CheckChoices sets whether the mark m, nil for none, still fits the item's
// stored content.
func CheckChoices(ctx context.Context, m *pipeline.ChoicesDone, content json.RawMessage) error {
	if m == nil {
		return nil
	}
	release, err := doc.AcquireValidation(ctx, len(content))
	if err != nil {
		return err
	}
	defer release()
	digest, err := choicesDigest(content)
	m.Current = err == nil && digest == m.Digest
	return err
}

// CheckChoicesSeen refuses to mark the choices at content revision rev as done
// for a caller who saw those of another one, nil for a caller that doesn't say:
// nobody finishes choices they haven't seen.
func CheckChoicesSeen(done bool, seen *int64, rev int64) error {
	if !done || seen == nil || *seen == rev {
		return nil
	}
	return Conflict("choices_changed", "the content is at revision %d, not %d: read the choices again before you mark them as done", rev, *seen)
}

// ChoicesChange is what MarkChoices did: the mark before and after, nil for
// none.
type ChoicesChange struct{ From, To *pipeline.ChoicesDone }

// Changed reports whether there is anything to record: marking always is,
// clearing only when there was a mark.
func (c ChoicesChange) Changed() bool { return c.From != nil || c.To != nil }

// Record adds who made each mark to the command's recorded values.
func (c ChoicesChange) Record(f *pipeline.FieldChanges) {
	value := func(m *pipeline.ChoicesDone) *pipeline.FieldValue {
		if m == nil {
			return nil
		}
		return pipeline.TextValue(m.By)
	}
	f.RecordChange("choicesDone", value(c.From), value(c.To))
}

// MarkChoices marks an item's choices, in its stored content, as done by the
// actor; done false takes the mark away. An item without a choice list can't
// be marked. mark makes the actor's mark for a digest.
func MarkChoices(ctx context.Context, p pipeline.ChoicesPort, itemID string, content json.RawMessage, done bool,
	mark func(digest string) pipeline.ChoicesDone) (ChoicesChange, error) {
	var c ChoicesChange
	var err error
	if c.From, err = p.ChoicesDone(ctx, itemID); err != nil {
		return c, err
	}
	if !done {
		if c.From == nil {
			return c, nil
		}
		return c, p.ClearChoicesDone(ctx, itemID)
	}
	digest, err := choicesDigest(content)
	if err != nil {
		return c, err
	}
	if digest == "" {
		return c, Invalid("no_choice_list", "there is no choice list here: only a :::choose-one or :::choose-any list can be marked as done")
	}
	m := mark(digest)
	c.To = &m
	return c, p.SetChoicesDone(ctx, itemID, m)
}
