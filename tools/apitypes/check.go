package apitypes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Checker compares real JSON with the schema, and keeps which types and
// fields it saw. It is safe for concurrent use.
type Checker struct {
	schema *Schema

	mu    sync.Mutex
	seen  map[string]bool // types, by TypeScript name, and fields, by Config's name
	empty map[string]bool // fields that came as [] or {}
}

// NewChecker is a checker that has seen nothing.
func (s *Schema) NewChecker() *Checker {
	return &Checker{schema: s, seen: map[string]bool{}, empty: map[string]bool{}}
}

// Saw says whether a type (by its TypeScript name) or a field (as Config names
// it) was in what Check was given.
func (c *Checker) Saw(name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.seen[name]
}

// SawEmpty says whether a field came as [] or {}: the proof that the server
// sends that, and not null, when it has nothing.
func (c *Checker) SawEmpty(field string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.empty[field]
}

// Check lists where raw isn't a value of the TypeScript type ts, which may be
// a list (OrgSummary[]).
func (c *Checker) Check(ts string, raw []byte) []string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return []string{fmt.Sprintf("%s: not JSON: %v", ts, err)}
	}
	t := jsonType{kind: ref, name: ts}
	if elem, ok := strings.CutSuffix(ts, "[]"); ok {
		t = jsonType{kind: list, elem: &jsonType{kind: ref, name: elem}}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.check(ts, t, v)
}

func (c *Checker) check(at string, t jsonType, v any) []string {
	ok := true
	switch t.kind {
	case unknown:
	case text:
		_, ok = v.(string)
	case number:
		_, ok = v.(json.Number)
	case boolean:
		_, ok = v.(bool)
	case nullable:
		if v != nil {
			return c.check(at, *t.elem, v)
		}
	case list:
		items, isList := v.([]any)
		ok = isList
		var out []string
		for i, item := range items {
			out = append(out, c.check(fmt.Sprintf("%s[%d]", at, i), *t.elem, item)...)
		}
		if ok {
			return out
		}
	case dict:
		object, isObject := v.(map[string]any)
		ok = isObject
		var out []string
		for _, k := range sortedKeys(object) {
			out = append(out, c.check(at+"."+k, *t.elem, object[k])...)
		}
		if ok {
			return out
		}
	case ref:
		return c.checkNamed(at, t.name, v)
	}
	if !ok {
		return []string{fmt.Sprintf("%s: want %s, got %s", at, t, short(v))}
	}
	return nil
}

func (c *Checker) checkNamed(at, name string, v any) []string {
	c.seen[name] = true
	for _, u := range c.schema.unions {
		if u.TS != name {
			continue
		}
		if s, ok := v.(string); !ok || !slices.Contains(u.values, s) {
			return []string{fmt.Sprintf("%s: want one of %s, got %s", at, name, short(v))}
		}
		return nil
	}
	for _, st := range c.schema.structs {
		if st.TS == name {
			return c.checkStruct(at, st, v)
		}
	}
	return []string{fmt.Sprintf("%s: there is no type %s", at, name)}
}

func (c *Checker) checkStruct(at string, st structType, v any) []string {
	object, ok := v.(map[string]any)
	if !ok {
		return []string{fmt.Sprintf("%s: want %s, got %s", at, st.TS, short(v))}
	}
	var out []string
	known := map[string]bool{}
	for _, f := range st.fields {
		known[f.name] = true
		value, sent := object[f.name]
		if !sent {
			if !f.optional {
				out = append(out, fmt.Sprintf("%s.%s: not sent, but not optional", at, f.name))
			}
			continue
		}
		c.seen[f.goName] = true
		if s := short(value); s == "[]" || s == "{}" {
			c.empty[f.goName] = true
		}
		out = append(out, c.check(at+"."+f.name, f.typ, value)...)
	}
	for _, k := range sortedKeys(object) {
		if !known[k] {
			out = append(out, fmt.Sprintf("%s.%s: sent, but not in %s", at, k, st.TS))
		}
	}
	return out
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// short is v in a message.
func short(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	if len(raw) > 60 {
		return string(raw[:60]) + "…"
	}
	return string(raw)
}
