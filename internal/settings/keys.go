package settings

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The declared keys (AD-6).
const (
	// KeyRootAccess: off limits root to instance administration and stops
	// root's Admin bypass in organizations (AD-5). Instance only, on by
	// default.
	KeyRootAccess = "root_access"
	// KeyKBEnabled is a workspace's KB switch (FR-14), off by default.
	KeyKBEnabled = "kb_enabled"
	// KeyStatusTemplate and KeyTypeTemplate are what a new project copies
	// (FR-16).
	KeyStatusTemplate = "status_template"
	KeyTypeTemplate   = "type_template"
	// KeyUploadLimit is the largest file an upload may be, in megabytes
	// (FR-27, AD-20). Instance only, 25 by default.
	KeyUploadLimit = "upload_limit"
	// KeyVersionRetention is the fixed v1 history policy (FR-68).
	KeyVersionRetention = "version_retention"
)

// VersionRetentionDays is the instance's fixed v1 policy.
const VersionRetentionDays = 3

// VersionRetention returns the duration of the resolved retention policy.
func VersionRetention(e Effective) (time.Duration, error) {
	var days int
	if err := json.Unmarshal(e.Value, &days); err != nil || days != VersionRetentionDays {
		return 0, invalid("version_retention must be %d days", VersionRetentionDays)
	}
	return time.Duration(days) * 24 * time.Hour, nil
}

// Upload limit bounds, in megabytes.
const (
	DefaultUploadLimitMB = 25
	MaxUploadLimitMB     = 1024
)

// UploadLimitBytes is an effective upload_limit in bytes (MB × 1,048,576);
// a value that does not read as megabytes gives the default.
func UploadLimitBytes(e Effective) int64 {
	var mb int64
	if err := json.Unmarshal(e.Value, &mb); err != nil || mb < 1 || mb > MaxUploadLimitMB {
		mb = DefaultUploadLimitMB
	}
	return mb << 20
}

func normalizeUploadLimit(v json.RawMessage) (json.RawMessage, error) {
	var f float64
	if err := json.Unmarshal(v, &f); err != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) ||
		f != float64(int64(f)) || f < 1 || f > MaxUploadLimitMB {
		return nil, invalid("upload_limit is a whole number of megabytes from 1 to %d", MaxUploadLimitMB)
	}
	return mustJSON(int64(f)), nil
}

// Status categories (FR-44).
var Categories = []string{"backlog", "unstarted", "started", "done"}

// TemplateStatus is one status of a status template.
type TemplateStatus struct {
	Name     string `json:"name"`
	Category string `json:"category"`
}

// TemplateType is one issue type of a type template.
type TemplateType struct {
	Name string `json:"name"`
}

// Template limits.
const (
	MaxTemplateItems   = 30
	MaxTemplateNameLen = 30
)

// DefaultStatusTemplate and DefaultTypeTemplate are the instance defaults
// (FR-16).
var (
	DefaultStatusTemplate = []TemplateStatus{
		{"Backlog", "backlog"}, {"Todo", "unstarted"}, {"In progress", "started"}, {"Review", "started"}, {"Done", "done"},
	}
	DefaultTypeTemplate = []TemplateType{{"Task"}, {"Bug"}, {"Feature"}}
)

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// invalid is `validation` without details.reason, unlike shared.Invalid:
// adding a reason would change what clients see.
func invalid(format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeValidation, format, args...)
}

func normalizeBool(v json.RawMessage) (json.RawMessage, error) {
	var b bool
	if err := json.Unmarshal(v, &b); err != nil || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
		return nil, invalid("value must be true or false")
	}
	return mustJSON(b), nil
}

// CleanName trims a status or type name and checks its length.
func CleanName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" || utf8.RuneCountInString(n) > MaxTemplateNameLen || strings.ContainsAny(n, "\r\n\t") {
		return "", invalid("names must be 1 to %d characters on one line", MaxTemplateNameLen)
	}
	return n, nil
}

// ValidCategory reports whether c is a status category.
func ValidCategory(c string) bool {
	for _, k := range Categories {
		if k == c {
			return true
		}
	}
	return false
}

// DecodeStatusTemplate reads and checks a status template: 1..30 statuses,
// unique names (case-insensitive), at least one in the done category.
func DecodeStatusTemplate(v json.RawMessage) ([]TemplateStatus, error) {
	var in []TemplateStatus
	if err := json.Unmarshal(v, &in); err != nil {
		return nil, invalid("a status template is a list of {name, category}")
	}
	if len(in) == 0 || len(in) > MaxTemplateItems {
		return nil, invalid("a status template has 1 to %d statuses", MaxTemplateItems)
	}
	seen := map[string]bool{}
	done := false
	for i := range in {
		n, err := CleanName(in[i].Name)
		if err != nil {
			return nil, err
		}
		if seen[strings.ToLower(n)] {
			return nil, invalid("status %q appears twice", n)
		}
		seen[strings.ToLower(n)] = true
		if !ValidCategory(in[i].Category) {
			return nil, invalid("category must be backlog, unstarted, started or done")
		}
		done = done || in[i].Category == "done"
		in[i].Name = n
	}
	if !done {
		return nil, invalid("a status template needs a status in the done category")
	}
	return in, nil
}

// DecodeTypeTemplate reads and checks a type template: 1..30 types with
// unique names.
func DecodeTypeTemplate(v json.RawMessage) ([]TemplateType, error) {
	var in []TemplateType
	if err := json.Unmarshal(v, &in); err != nil {
		return nil, invalid("a type template is a list of {name}")
	}
	if len(in) == 0 || len(in) > MaxTemplateItems {
		return nil, invalid("a type template has 1 to %d types", MaxTemplateItems)
	}
	seen := map[string]bool{}
	for i := range in {
		n, err := CleanName(in[i].Name)
		if err != nil {
			return nil, err
		}
		if seen[strings.ToLower(n)] {
			return nil, invalid("type %q appears twice", n)
		}
		seen[strings.ToLower(n)] = true
		in[i].Name = n
	}
	return in, nil
}

// Bool reads an effective boolean value.
func (e Effective) Bool() bool {
	var b bool
	_ = json.Unmarshal(e.Value, &b)
	return b
}

func init() {
	containers := []Level{LevelInstance, LevelOrg, LevelWorkspace}
	Register(Def{Key: KeyRootAccess, Type: "bool", Levels: []Level{LevelInstance}, Default: mustJSON(true), Normalize: normalizeBool})
	Register(Def{Key: KeyUploadLimit, Type: "megabytes", Levels: []Level{LevelInstance}, Default: mustJSON(DefaultUploadLimitMB), Normalize: normalizeUploadLimit})
	Register(Def{Key: KeyVersionRetention, Type: "days", Levels: []Level{LevelInstance}, Default: mustJSON(VersionRetentionDays), ReadOnly: true})
	Register(Def{Key: KeyKBEnabled, Type: "bool", Levels: containers, Default: mustJSON(false), Normalize: normalizeBool})
	Register(Def{
		Key: KeyStatusTemplate, Type: "status_template", Levels: containers, Default: mustJSON(DefaultStatusTemplate),
		Normalize: func(v json.RawMessage) (json.RawMessage, error) {
			t, err := DecodeStatusTemplate(v)
			if err != nil {
				return nil, err
			}
			return mustJSON(t), nil
		},
	})
	Register(Def{
		Key: KeyTypeTemplate, Type: "type_template", Levels: containers, Default: mustJSON(DefaultTypeTemplate),
		Normalize: func(v json.RawMessage) (json.RawMessage, error) {
			t, err := DecodeTypeTemplate(v)
			if err != nil {
				return nil, err
			}
			return mustJSON(t), nil
		},
	})
}
