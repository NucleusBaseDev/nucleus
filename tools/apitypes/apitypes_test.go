package apitypes

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/tools/apitypes/testdata/sample"
)

const repoRoot = "../.."

func sampleConfig() Config {
	return Config{
		Dirs: []string{"tools/apitypes/testdata/sample"},
		Unions: []Union{
			{TS: "Color", Values: []string{"sample.Color"}, Doc: "A colour."},
			{TS: "Mood", Values: []string{"sample.Moods"}, Const: "MOODS"},
			{TS: "Size", Values: []string{"sample.Size*", `"huge"`}},
			{TS: "Small", Values: []string{"sample.SizeSmall"}},
		},
		Types:  []Named{{"sample.Inner", "Inner"}, {"sample.All", "All"}, {"sample.Later", "Later"}},
		Fields: map[string]string{"sample.All.mood": "Mood", "sample.All.moods": "Mood"},
		NonNil: []string{"sample.All.listSet"},
	}
}

func loadSample(t *testing.T) *Schema {
	t.Helper()
	s, err := Load(repoRoot, sampleConfig())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTypeScript(t *testing.T) {
	want, err := os.ReadFile("testdata/sample.gen.ts")
	if err != nil {
		t.Fatal(err)
	}
	got := loadSample(t).TypeScript()
	if string(got) != string(want) {
		t.Errorf("differs from testdata/sample.gen.ts:\n%s", got)
	}
	if again := loadSample(t).TypeScript(); string(again) != string(got) {
		t.Error("a second run gives another text")
	}
}

// What encoding/json writes for a value, empty and full, is a value of the
// generated type.
func TestCheckAcceptsWhatGoWrites(t *testing.T) {
	now, big := time.Now(), int64(1)
	inner := []sample.Inner{{OK: true}}
	full := sample.All{
		Name: "a", Base: sample.Base{ID: "1"}, Color: sample.Blue, Mood: "calm", Moods: []string{"calm"}, Big: 1, BigPtr: &big,
		Raw: json.RawMessage(`{"x":[1]}`), Any: 1, At: now, AtEmpty: now, AtZero: now, AtPtr: &now, AtOpt: &now,
		List: inner, ListOpt: inner, ListSet: inner, Ptrs: []*sample.Inner{nil, {}}, Bytes: []byte("x"), Dict: map[string]int{"a": 1},
		ByNumber: map[int]sample.Inner{1: {}}, Zero: sample.Inner{OK: true}, Ptr: &sample.Inner{}, PtrOpt: &sample.Inner{},
	}
	empty := sample.All{Color: sample.Red, Mood: "it's fine", ListSet: []sample.Inner{}}
	c := loadSample(t).NewChecker()
	for name, v := range map[string]sample.All{"full": full, "empty": empty} {
		t.Run(name, func(t *testing.T) {
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range c.Check("All", raw) {
				t.Errorf("%s\n%s", p, raw)
			}
		})
	}
	if !c.Saw("Inner") || !c.Saw("sample.All.listSet") || !c.SawEmpty("sample.All.listSet") {
		t.Error("the checker forgot what it saw")
	}
	if c.Saw("Size") || c.SawEmpty("sample.All.list") {
		t.Error("the checker saw what wasn't there")
	}
}

func TestCheckRefuses(t *testing.T) {
	valid, err := json.Marshal(sample.All{Color: sample.Red, Mood: "calm", ListSet: []sample.Inner{}})
	if err != nil {
		t.Fatal(err)
	}
	c := loadSample(t).NewChecker()
	for name, tc := range map[string]struct {
		field string
		value any // nil removes the field
		want  string
	}{
		"nil where a list is promised": {"listSet", json.RawMessage("null"), "All.listSet: want Inner[], got null"},
		"a missing field":              {"id", nil, "All.id: not sent, but not optional"},
		"a new field":                  {"extra", 1, "All.extra: sent, but not in All"},
		"a value outside the list":     {"color", "green", `All.color: want one of Color, got "green"`},
		"null for an optional field":   {"ptrOpt", json.RawMessage("null"), "All.ptrOpt: want Inner, got null"},
		"another type":                 {"ratio", "1", `All.ratio: want number, got "1"`},
		"another type in a list":       {"fixed", []any{1, "x"}, `All.fixed[1]: want number, got "x"`},
		"another type in a map":        {"dict", map[string]any{"k": true}, "All.dict.k: want number, got true"},
		"a list for a map":             {"dict", []int{}, "All.dict: want Record<string, number>, got []"},
	} {
		t.Run(name, func(t *testing.T) {
			var v map[string]any
			if err := json.Unmarshal(valid, &v); err != nil {
				t.Fatal(err)
			}
			if v[tc.field] = tc.value; tc.value == nil {
				delete(v, tc.field)
			}
			raw, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			if got := c.Check("All", raw); len(got) != 1 || got[0] != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	if got := c.Check("Inner[]", []byte(`[{"ok":true},{"ok":1}]`)); len(got) != 1 || got[0] != "Inner[][1].ok: want boolean, got 1" {
		t.Errorf("a list = %q", got)
	}
	if got := c.Check("Nope", []byte(`{}`)); len(got) != 1 || !strings.Contains(got[0], "there is no type Nope") {
		t.Errorf("an unknown type = %q", got)
	}
	if got := c.Check("All", []byte(`<html>`)); len(got) != 1 || !strings.Contains(got[0], "not JSON") {
		t.Errorf("no JSON = %q", got)
	}
}

// What the generator can't write exactly, or what matches nothing, stops it.
func TestLoadRefuses(t *testing.T) {
	typed := func(name string) func(*Config) {
		return func(c *Config) { c.Types = append(c.Types, Named{"sample." + name, name}) }
	}
	union := func(values ...string) func(*Config) {
		return func(c *Config) { c.Unions = append(c.Unions, Union{TS: "New", Values: values}) }
	}
	for name, tc := range map[string]struct {
		change func(*Config)
		want   string
	}{
		"its own JSON in a field":       {typed("Stamped"), "sample.Stamp writes its own JSON"},
		"its own JSON embedded":         {typed("StampedEmbed"), "sample.StampedEmbed writes its own JSON"},
		"its own JSON":                  {typed("Stamp"), "sample.Stamp writes its own JSON"},
		"an unlisted struct":            {func(c *Config) { typed("Unlisted")(c); c.Types = c.Types[3:] }, "sample.Inner has no TypeScript name: list it in Types"},
		"an unlisted closed list":       {func(c *Config) { *c = Config{Dirs: c.Dirs}; typed("Colored")(c) }, "sample.Color is a closed list of values: list it in Unions"},
		"a struct without a name":       {typed("Anonymous"), "give it a name and list it in Types"},
		"a channel":                     {typed("Channel"), "sample.Channel.C: chan int isn't supported"},
		"a complex number":              {typed("Complex"), "complex128 has no JSON"},
		"a map JSON has no keys for":    {typed("Keys"), "a map with bool keys isn't supported"},
		"an embedded pointer":           {typed("PtrEmbed"), "only plain structs are supported"},
		"one name twice in a struct":    {typed("Twice"), "sample.Other has two fields called A"},
		"a type that isn't there":       {typed("Gone"), "there is no sample.Gone"},
		"a type that is no struct":      {typed("Count"), "sample.Count is no struct"},
		"a type listed twice":           {typed("Inner"), "sample.Inner is listed twice"},
		"two types of one name":         {func(c *Config) { c.Types = append(c.Types, Named{"sample.One", "Color"}) }, "two types are called Color"},
		"a union of an unknown name":    {union("sample.Gone"), "there is no sample.Gone"},
		"a union of an unknown package": {union("gone.X*"), "there is no package gone"},
		"a union of nothing":            {union("sample.Gone*"), "sample.Gone* has no values"},
		"a union of a number":           {union("sample.MaxSize"), "no string type, constant or variable"},
		"a union of a computed list":    {union("sample.Computed"), "Computed isn't declared with its values"},
		"a union of numbers":            {union("sample.Counts"), "Counts holds something else than string constants"},
		"one value twice":               {union("sample.SizeSmall", `"small"`), `"small" is listed twice`},
		"a field that isn't there":      {func(c *Config) { c.Fields["sample.All.gone"] = "Mood" }, "sample.All.gone names no such field"},
		"a union that isn't there":      {func(c *Config) { c.Fields["sample.All.name"] = "Gone" }, "there is no union Gone"},
		"a union for a number":          {func(c *Config) { c.Fields["sample.All.ratio"] = "Mood" }, "only a plain string takes a union"},
		"NonNil for no list":            {func(c *Config) { c.NonNil = append(c.NonNil, "sample.All.ptr") }, "sample.All.ptr is never null"},
		"NonNil for an optional list":   {func(c *Config) { c.NonNil = append(c.NonNil, "sample.All.listOpt") }, "sample.All.listOpt is never null"},
		"NonNil that isn't there":       {func(c *Config) { c.NonNil = append(c.NonNil, "sample.All.gone") }, "sample.All.gone names no such field"},
		"a folder that isn't there":     {func(c *Config) { c.Dirs = []string{"tools/apitypes/testdata/gone"} }, "go list"},
	} {
		t.Run(name, func(t *testing.T) {
			c := sampleConfig()
			tc.change(&c)
			if _, err := Load(repoRoot, c); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		})
	}
}

// A field renamed in Go makes the file stale until it is written again.
func TestUpdateAndCheck(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const source = "package app\n\ntype Item struct {\n\tName string `json:\"name\"`\n}\n"
	write("go.mod", "module example.com/app\n\ngo 1.27\n")
	write("app/app.go", source)
	write("web/src/data/README", "")
	c := Config{Dirs: []string{"app"}, Types: []Named{{"app.Item", "Item"}}}

	if err := check(root, c); !errors.Is(err, ErrStale) || !strings.Contains(err.Error(), Command) {
		t.Errorf("without the file = %v", err)
	}
	for _, want := range []bool{true, false} {
		if changed, err := update(root, c); err != nil || changed != want {
			t.Errorf("update = %v %v, want %v", changed, err, want)
		}
	}
	if err := check(root, c); err != nil {
		t.Errorf("after the update = %v", err)
	}
	write("app/app.go", strings.Replace(source, `"name"`, `"title"`, 1))
	if err := check(root, c); !errors.Is(err, ErrStale) {
		t.Errorf("after a rename in Go = %v", err)
	}
	if changed, err := update(root, c); err != nil || !changed {
		t.Errorf("update after the rename = %v %v", changed, err)
	}
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(File)))
	if err != nil || !strings.Contains(string(text), "  title: string\n") || strings.Contains(string(text), "\r") {
		t.Errorf("file = %q %v", text, err)
	}
	write(File, strings.ReplaceAll(string(text), "\n", "\r\n"))
	if err := check(root, c); !errors.Is(err, ErrStale) {
		t.Errorf("with CRLF = %v", err)
	}
	write("app/app.go", "package app\n\ntype Item struct { Name missing }\n")
	if err := check(root, c); err == nil || errors.Is(err, ErrStale) {
		t.Errorf("Go that doesn't compile = %v", err)
	}
	if _, err := update(root, c); err == nil {
		t.Error("Go that doesn't compile was written")
	}
}
