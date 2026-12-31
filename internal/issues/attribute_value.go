package issues

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- issues.SetAttribute ----------------------------------------------------

// SetAttribute sets an issue's value of a custom attribute that applies to
// its project, named by id or name; null or "" clears it. It is a field
// command: last write wins (AD-12), versioned like the built-in fields.
type SetAttribute struct {
	orgCmd
	IssueID   string          `json:"issueId"`
	Attribute string          `json:"attribute"`
	Value     json.RawMessage `json:"value"`

	name string
}

func (c *SetAttribute) Action() string        { return CmdSetAttribute }
func (c *SetAttribute) Target() access.Target { return c.target(KindIssue, c.IssueID) }

// ActivityFields names the attribute changed: "custom:<name>".
func (c *SetAttribute) ActivityFields() []string {
	if c.name == "" {
		return []string{"custom"}
	}
	return []string{"custom:" + c.name}
}

func setAttribute(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetAttribute) (any, error) {
	if err := shared.CheckID("issueId", c.IssueID); err != nil {
		return nil, err
	}
	p := port(tx)
	i, err := liveIssue(ctx, p, c.IssueID)
	if err != nil {
		return nil, err
	}
	pr, err := liveProject(ctx, p, i.ProjectID)
	if err != nil {
		return nil, err
	}
	defs, err := p.AttributeDefs(ctx)
	if err != nil {
		return nil, err
	}
	d, err := namedAttribute(Applicable(defs, pr.WorkspaceID), c.Attribute)
	if err != nil {
		return nil, err
	}
	c.name = d.Name
	value, err := attributeValue(ctx, p, d, i.ProjectID, c.Value)
	if err != nil {
		return nil, err
	}
	old, had := i.CustomByID[d.ID]
	if (value == nil && !had) || (value != nil && had && string(old) == string(value)) {
		return issueResult{i.ID}, nil
	}
	values, err := attributeTexts(ctx, tx, d, old, value)
	if err != nil {
		return nil, err
	}
	if err := p.SetIssueAttribute(ctx, i.ID, d.ID, value); err != nil {
		return nil, err
	}
	c.RecordChange("custom:"+d.Name, values[0], values[1])
	c.changed(KindIssue, i.ID)
	return issueResult{i.ID}, nil
}

// attributeTexts is each stored value of the attribute as a recorded value;
// nil for none.
func attributeTexts(ctx context.Context, tx pipeline.Tx, d AttributeDef, stored ...json.RawMessage) ([]*pipeline.FieldValue, error) {
	texts := make([]string, len(stored))
	for k, raw := range stored {
		// A number's JSON is how it reads; every other type is a string.
		if raw != nil && json.Unmarshal(raw, &texts[k]) != nil {
			texts[k] = string(raw)
		}
	}
	if d.Type == AttrTypeUser {
		return userValues(ctx, tx, texts...)
	}
	out := make([]*pipeline.FieldValue, len(texts))
	for k, s := range texts {
		out[k] = pipeline.TextValue(s)
	}
	return out, nil
}

// plainNumber is a number written as a string: a plain decimal, no hex,
// underscores, Inf or NaN.
var plainNumber = regexp.MustCompile(`^-?\d+(\.\d+)?([eE][-+]?\d+)?$`)

// namedAttribute is the applicable attribute with the id or name ref;
// `validation` listing the valid names otherwise.
func namedAttribute(defs []AttributeDef, ref string) (AttributeDef, error) {
	for _, d := range defs {
		if d.ID == ref {
			return d, nil
		}
	}
	for _, d := range defs {
		if sameName(d.Name, ref) {
			return d, nil
		}
	}
	valid := make([]string, len(defs))
	for k, d := range defs {
		valid[k] = d.Name
	}
	return AttributeDef{}, shared.Invalid("attribute", "%q is not a custom attribute of this project", ref).
		WithDetails(map[string]any{"reason": "attribute", "valid": valid})
}

// badValue is `validation` reason attribute_value naming the type.
func badValue(d AttributeDef, format string, args ...any) error {
	details := map[string]any{"reason": "attribute_value", "attribute": d.Name, "type": d.Type}
	if d.Type == AttrTypeSelect {
		details["valid"] = d.Options
	}
	return shared.Invalid("attribute_value", format, args...).WithDetails(details)
}

// attributeValue checks a value against the attribute's type and returns
// its stored JSON; nil clears the value.
func attributeValue(ctx context.Context, p MemberLookup, d AttributeDef, projectID string, raw json.RawMessage) (json.RawMessage, error) {
	if shared.Absent(raw) {
		return nil, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, badValue(d, "the value is not valid JSON")
	}
	s, isString := v.(string)
	if isString {
		s = strings.TrimFunc(norm.NFC.String(s), shared.Invisible)
		if s == "" {
			return nil, nil
		}
	}
	switch d.Type {
	case AttrTypeText:
		if !isString {
			return nil, badValue(d, "%s takes text", d.Name)
		}
		return textValue(d, s)
	case AttrTypeNumber:
		if isString {
			return writtenNumber(d, s)
		}
		f, ok := v.(float64)
		if !ok {
			return nil, badValue(d, "%s takes a number", d.Name)
		}
		return numberValue(d, f)
	case AttrTypeSelect:
		k := slices.IndexFunc(d.Options, func(o string) bool { return isString && sameName(o, s) })
		if k < 0 {
			return nil, badValue(d, "%s takes one of its options", d.Name)
		}
		return json.Marshal(d.Options[k])
	case AttrTypeDate:
		if !isString || !ValidDate(s) {
			return nil, badValue(d, "%s takes a date YYYY-MM-DD", d.Name)
		}
		return json.Marshal(s)
	case AttrTypeUser:
		if !isString {
			return nil, badValue(d, "%s takes a member of the project", d.Name)
		}
		return userValue(ctx, p, d, projectID, s)
	}
	return nil, badValue(d, "unknown attribute type %s", d.Type)
}

func textValue(d AttributeDef, s string) (json.RawMessage, error) {
	if utf8.RuneCountInString(s) > MaxTextValueLen {
		return nil, badValue(d, "%s takes at most %d characters", d.Name, MaxTextValueLen)
	}
	if strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return nil, badValue(d, "%s contains a control character", d.Name)
	}
	return json.Marshal(s)
}

// writtenNumber is numberValue for a number sent as a string, as MCP clients
// do: only a plain decimal.
func writtenNumber(d AttributeDef, s string) (json.RawMessage, error) {
	if !plainNumber.MatchString(s) {
		return nil, badValue(d, "%s takes a number", d.Name)
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, badValue(d, "%s takes a number", d.Name)
	}
	return numberValue(d, f)
}

func numberValue(d AttributeDef, f float64) (json.RawMessage, error) {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return nil, badValue(d, "%s takes a finite number", d.Name)
	}
	return json.Marshal(f)
}

// userValue stores a member, named by username or id, as the user id.
func userValue(ctx context.Context, p MemberLookup, d AttributeDef, projectID, ref string) (json.RawMessage, error) {
	members, err := p.ProjectMembers(ctx, projectID)
	if err != nil {
		return nil, err
	}
	m, ok := namedMember(members, ref, true)
	if !ok {
		valid := make([]string, len(members))
		for k, x := range members {
			valid[k] = x.Username
		}
		return nil, shared.Invalid("attribute_value", "%q is not a member of this project", ref).
			WithDetails(map[string]any{"reason": "attribute_value", "attribute": d.Name, "type": d.Type, "valid": valid})
	}
	return json.Marshal(m.UserID)
}
