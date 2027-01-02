package pipeline

import (
	"reflect"
	"unicode/utf8"
)

// MaxValueLen caps the text of a recorded value, in characters. No current
// field is longer; an old one may be.
const MaxValueLen = 500

// FieldValue is a field's value as it read when a command changed it, so that
// a later rename or deletion leaves history as it was.
type FieldValue struct {
	// Text is the value as people read it: a status's name, a username, a
	// date YYYY-MM-DD. It is "" when the value is withheld.
	Text string `json:"text"`
	// Key is the key of the issue that the value names.
	Key string `json:"key,omitempty"`
	// ID is the user or item that the value names.
	ID string `json:"id,omitempty"`
	// Kind is the kind of the item that the value names: issue, folder or
	// project. Such an item has permissions of its own, so a reader returns
	// the value only to someone who can open the item now.
	Kind string `json:"kind,omitempty"`
	// Cut says that Text is only the start of a longer value.
	Cut bool `json:"cut,omitempty"`
	// Withheld says that there was a value, which the reader may not see or
	// whose item is gone. Only Kind comes with it.
	Withheld bool `json:"withheld,omitempty"`
}

// TextValue is a value that names nothing else; nil, no value, for "".
func TextValue(s string) *FieldValue {
	if s == "" {
		return nil
	}
	return &FieldValue{Text: s}
}

// FieldChange is one changed field with its value before and after; null is
// no value. A list, such as the labels, has Added and Removed instead.
type FieldChange struct {
	// Field is the name that the activity's changed fields use.
	Field   string      `json:"field"`
	From    *FieldValue `json:"from"`
	To      *FieldValue `json:"to"`
	Added   []string    `json:"added,omitempty"`
	Removed []string    `json:"removed,omitempty"`
}

// ChangeSource is implemented by a command that records the values it
// changed on its target, for the activity.
type ChangeSource interface {
	RecordedChanges() []FieldChange
}

// ItemChanger is implemented by a command that also makes, on many items at
// once, the change that another command makes on one. Each of these items gets
// an activity entry and an event of its own, as from that other command.
type ItemChanger interface {
	// ItemChange names the other command and what it changed on item; false
	// for an item that the command changed as itself.
	ItemChange(item ItemRef) (command string, changes []FieldChange, ok bool)
}

// NameOn is the name of the command that changed item, as its activity and
// events tell it: an ItemChanger's may be another's.
func (c *Call) NameOn(item ItemRef) string {
	if m, ok := c.Command.(ItemChanger); ok {
		if name, _, ok := m.ItemChange(item); ok {
			return name
		}
	}
	return c.Name
}

// FieldChanges records the values a command's handler changed. Embed it in a
// command; it is not part of the payload.
type FieldChanges struct {
	changes []FieldChange
}

// RecordChange records a field's value before and after. Two equal values are
// no change.
func (f *FieldChanges) RecordChange(field string, from, to *FieldValue) {
	if reflect.DeepEqual(from, to) {
		return
	}
	f.changes = append(f.changes, NewFieldChange(field, from, to))
}

// RecordListChange records what was added to and removed from a list.
func (f *FieldChanges) RecordListChange(field string, added, removed []string) {
	if len(added)+len(removed) > 0 {
		f.changes = append(f.changes, FieldChange{Field: field, Added: added, Removed: removed})
	}
}

// RecordedChanges implements ChangeSource.
func (f *FieldChanges) RecordedChanges() []FieldChange { return f.changes }

// NewFieldChange is a change of one value, each side cut to MaxValueLen.
func NewFieldChange(field string, from, to *FieldValue) FieldChange {
	return FieldChange{Field: field, From: cutValue(from), To: cutValue(to)}
}

func cutValue(v *FieldValue) *FieldValue {
	if v == nil || utf8.RuneCountInString(v.Text) <= MaxValueLen {
		return v
	}
	c := *v
	c.Text, c.Cut = string([]rune(v.Text)[:MaxValueLen]), true
	return &c
}
