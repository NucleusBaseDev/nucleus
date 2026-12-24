package apitypes

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Config says which Go types the web app reads and what Go's types can't say.
// Go names are written package.Name, and a field package.Struct.jsonName with
// the struct that declares it. An entry that matches nothing is an error, so
// the lists can't go stale.
type Config struct {
	// Dirs are the packages to load, from the repository root; the module's
	// packages they import come with them.
	Dirs []string
	// Types are the structs to write, in the file's order.
	Types []Named
	// Unions are the closed lists of values.
	Unions []Union
	// Fields gives a union to a field that Go declares as a plain string.
	Fields map[string]string
	// NonNil names the slices and maps the server never leaves nil.
	NonNil []string
}

// Named is a Go struct and its TypeScript name.
type Named struct{ Go, TS string }

// Union is a closed list of strings. Each value is a Go name (a string type
// with constants, a constant, a []string variable, or package.Prefix* for the
// constants that start so) or, when Go has no name for it, a "quoted" string.
type Union struct {
	TS     string
	Values []string
	// Const also writes the values, in order, as an array of this name.
	Const string
	Doc   string
}

// Schema is the types as the server's JSON has them.
type Schema struct {
	unions  []union
	structs []structType
}

type union struct {
	Union
	values []string
}

type structType struct {
	Named
	doc    string
	fields []field
}

type field struct {
	name     string // in JSON
	goName   string // as Config names it
	doc      string
	optional bool
	typ      jsonType
}

type kind int

const (
	unknown kind = iota // any JSON value, null included
	text
	number
	boolean
	list
	dict     // an object with any keys
	ref      // a struct or union of the schema, by its TypeScript name
	nullable // elem or null
)

type jsonType struct {
	kind kind
	elem *jsonType
	name string
}

// builder turns Go types into the schema.
type builder struct {
	*source
	cfg     Config
	tsNames map[string]string   // Go type -> TypeScript name
	unions  map[string][]string // by TypeScript name
	used    map[string]bool     // the Fields and NonNil entries that matched
}

// Load reads the types of c from the repository at root.
func Load(root string, c Config) (*Schema, error) {
	src, err := loadSource(root, c.Dirs)
	if err != nil {
		return nil, err
	}
	b := &builder{source: src, cfg: c, tsNames: map[string]string{}, unions: map[string][]string{}, used: map[string]bool{}}
	s := &Schema{}
	for _, u := range c.Unions {
		values, err := b.unionValues(u)
		if err != nil {
			return nil, fmt.Errorf("union %s: %w", u.TS, err)
		}
		b.unions[u.TS] = values
		s.unions = append(s.unions, union{u, values})
	}
	for _, n := range c.Types {
		if b.tsNames[n.Go] != "" {
			return nil, fmt.Errorf("%s is listed twice", n.Go)
		}
		b.tsNames[n.Go] = n.TS
	}
	for _, n := range c.Types {
		st, err := b.structType(n)
		if err != nil {
			return nil, err
		}
		s.structs = append(s.structs, st)
	}
	return s, errors.Join(b.unmatched(), s.duplicates())
}

func (b *builder) unmatched() error {
	var errs []error
	for _, name := range slices.Concat(slices.Sorted(maps.Keys(b.cfg.Fields)), b.cfg.NonNil) {
		if !b.used[name] {
			errs = append(errs, fmt.Errorf("%s names no such field of the listed types", name))
		}
	}
	return errors.Join(errs...)
}

func (s *Schema) duplicates() error {
	seen := map[string]bool{}
	var errs []error
	add := func(name string) {
		if seen[name] {
			errs = append(errs, fmt.Errorf("two types are called %s", name))
		}
		seen[name] = true
	}
	for _, u := range s.unions {
		add(u.TS)
	}
	for _, st := range s.structs {
		add(st.TS)
	}
	return errors.Join(errs...)
}

// lookup finds package.Name.
func (b *builder) lookup(name string) (types.Object, error) {
	pkg, id, _ := strings.Cut(name, ".")
	if p := b.byName[pkg]; p != nil {
		if o := p.Scope().Lookup(id); o != nil {
			return o, nil
		}
	}
	return nil, fmt.Errorf("there is no %s", name)
}

// ---- unions -----------------------------------------------------------------

func (b *builder) unionValues(u Union) ([]string, error) {
	var out []string
	for _, v := range u.Values {
		values, err := b.valuesOf(v, u.TS)
		if err != nil {
			return nil, err
		}
		if len(values) == 0 {
			return nil, fmt.Errorf("%s has no values", v)
		}
		out = append(out, values...)
	}
	for i, v := range out {
		if slices.Contains(out[:i], v) {
			return nil, fmt.Errorf("%q is listed twice", v)
		}
	}
	return out, nil
}

func (b *builder) valuesOf(name, ts string) ([]string, error) {
	if strings.HasPrefix(name, `"`) {
		v, err := strconv.Unquote(name)
		return []string{v}, err
	}
	if prefix, ok := strings.CutSuffix(name, "*"); ok {
		pkg, start, _ := strings.Cut(prefix, ".")
		p := b.byName[pkg]
		if p == nil {
			return nil, fmt.Errorf("there is no package %s", pkg)
		}
		return constants(p, func(c *types.Const) bool { return strings.HasPrefix(c.Name(), start) }), nil
	}
	o, err := b.lookup(name)
	if err != nil {
		return nil, err
	}
	switch o := o.(type) {
	case *types.TypeName:
		b.tsNames[name] = ts
		return constants(o.Pkg(), func(c *types.Const) bool { return types.Identical(c.Type(), o.Type()) }), nil
	case *types.Const:
		if o.Val().Kind() == constant.String {
			return []string{constant.StringVal(o.Val())}, nil
		}
	case *types.Var:
		return b.elements(o)
	}
	return nil, fmt.Errorf("%s is no string type, constant or variable", name)
}

// constants lists p's exported string constants that match, as declared.
func constants(p *types.Package, match func(*types.Const) bool) []string {
	var found []*types.Const
	for _, name := range p.Scope().Names() {
		if c, ok := p.Scope().Lookup(name).(*types.Const); ok && c.Exported() && c.Val().Kind() == constant.String && match(c) {
			found = append(found, c)
		}
	}
	slices.SortFunc(found, func(a, b *types.Const) int { return cmp.Compare(a.Pos(), b.Pos()) })
	var out []string
	for _, c := range found {
		out = append(out, constant.StringVal(c.Val()))
	}
	return out
}

// elements reads a slice variable's initial strings.
func (b *builder) elements(v *types.Var) ([]string, error) {
	lit, ok := b.values[v].(*ast.CompositeLit)
	if !ok {
		return nil, fmt.Errorf("%s isn't declared with its values", v.Name())
	}
	var out []string
	for _, e := range lit.Elts {
		val := b.infos[v.Pkg()].Types[e].Value
		if val == nil || val.Kind() != constant.String {
			return nil, fmt.Errorf("%s holds something else than string constants", v.Name())
		}
		out = append(out, constant.StringVal(val))
	}
	return out, nil
}

// ---- structs ----------------------------------------------------------------

func (b *builder) structType(n Named) (structType, error) {
	o, err := b.lookup(n.Go)
	if err != nil {
		return structType{}, err
	}
	st, ok := o.Type().Underlying().(*types.Struct)
	if !ok {
		return structType{}, fmt.Errorf("%s is no struct", n.Go)
	}
	if marshals(o.Type()) {
		return structType{}, fmt.Errorf("%s writes its own JSON: its fields don't say what is sent", n.Go)
	}
	fields, err := b.fields(n.Go, st)
	if err != nil {
		return structType{}, err
	}
	return structType{Named: n, doc: b.docs[o.Pos()], fields: fields}, nil
}

// fields is the struct's fields in JSON, with those of embedded structs in
// their place. As in encoding/json the outer field wins over an embedded one
// of the same name; two at the same depth, which it drops, are an error.
func (b *builder) fields(owner string, st *types.Struct) ([]field, error) {
	var out []field
	depths := map[string]int{}
	var walk func(owner string, st *types.Struct, depth int) error
	walk = func(owner string, st *types.Struct, depth int) error {
		for i := range st.NumFields() {
			v := st.Field(i)
			tag := reflect.StructTag(st.Tag(i)).Get("json")
			name, opts, _ := strings.Cut(tag, ",")
			if tag == "-" {
				continue
			}
			if v.Embedded() && name == "" {
				if inner, ok := types.Unalias(v.Type()).(*types.Named); ok && !marshals(inner) {
					if s, ok := inner.Underlying().(*types.Struct); ok {
						if err := walk(goName(inner), s, depth+1); err != nil {
							return err
						}
						continue
					}
				}
				return fmt.Errorf("%s embeds %s: only plain structs are supported", owner, v.Type())
			}
			if !v.Exported() {
				continue
			}
			if name == "" {
				name = v.Name()
			}
			if d, ok := depths[name]; ok {
				if d == depth {
					return fmt.Errorf("%s has two fields called %s", owner, name)
				}
				if d < depth {
					continue
				}
				out = slices.DeleteFunc(out, func(f field) bool { return f.name == name })
			}
			depths[name] = depth
			f, err := b.field(owner, name, strings.Split(opts, ","), v)
			if err != nil {
				return err
			}
			out = append(out, f)
		}
		return nil
	}
	return out, walk(owner, st, 0)
}

func (b *builder) field(owner, name string, opts []string, v *types.Var) (field, error) {
	f := field{name: name, goName: owner + "." + name, doc: b.docs[v.Pos()]}
	t, err := b.typeOf(v.Type())
	if err != nil {
		return f, fmt.Errorf("%s: %w", f.goName, err)
	}
	if slices.Contains(opts, "string") {
		t = asString(t)
	}
	f.optional = slices.Contains(opts, "omitzero") || slices.Contains(opts, "omitempty") && canBeEmpty(v.Type())
	if slices.Contains(b.cfg.NonNil, f.goName) {
		if t.kind != nullable || t.elem.kind != list && t.elem.kind != dict || f.optional {
			return f, fmt.Errorf("%s is never null: remove it from NonNil", f.goName)
		}
		b.used[f.goName] = true
		t = *t.elem
	}
	// Nil is left out, so null is never sent.
	if f.optional && t.kind == nullable {
		t = *t.elem
	}
	if ts := b.cfg.Fields[f.goName]; ts != "" {
		if t, err = b.withUnion(t, ts); err != nil {
			return f, fmt.Errorf("%s: %w", f.goName, err)
		}
		b.used[f.goName] = true
	}
	f.typ = t
	return f, nil
}

// withUnion is t with the union in place of its plain string.
func (b *builder) withUnion(t jsonType, ts string) (jsonType, error) {
	switch {
	case b.unions[ts] == nil:
		return t, fmt.Errorf("there is no union %s", ts)
	case t.kind == text:
		return jsonType{kind: ref, name: ts}, nil
	case t.kind == nullable || t.kind == list:
		e, err := b.withUnion(*t.elem, ts)
		return jsonType{kind: t.kind, elem: &e}, err
	}
	return t, errors.New("only a plain string takes a union")
}

// asString is the type under the ",string" option, which quotes numbers and
// booleans, also behind a pointer.
func asString(t jsonType) jsonType {
	switch t.kind {
	case number, boolean:
		return jsonType{kind: text}
	case nullable:
		if e := asString(*t.elem); e.kind == text {
			return jsonType{kind: nullable, elem: &e}
		}
	}
	return t
}

// canBeEmpty says whether omitempty ever leaves out a value of this type: it
// never does for a struct, times included.
func canBeEmpty(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Struct:
		return false
	case *types.Array:
		return u.Len() == 0
	}
	return true
}

// ---- types ------------------------------------------------------------------

// opaque are the types with their own JSON that the API uses.
var opaque = map[string]jsonType{
	"time.Time":                    {kind: text}, // RFC 3339
	"encoding/json.RawMessage":     {kind: unknown},
	"encoding/json/jsontext.Value": {kind: unknown},
}

func (b *builder) typeOf(t types.Type) (jsonType, error) {
	t = types.Unalias(t)
	if n, ok := t.(*types.Named); ok {
		if o, ok := opaque[n.Obj().Pkg().Path()+"."+n.Obj().Name()]; ok {
			return o, nil
		}
		if ts := b.tsNames[goName(n)]; ts != "" {
			return jsonType{kind: ref, name: ts}, nil
		}
		if err := b.unlisted(n); err != nil {
			return jsonType{}, err
		}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return basic(u)
	case *types.Interface:
		return jsonType{kind: unknown}, nil
	case *types.Pointer:
		return b.wrap(nullable, u.Elem())
	case *types.Slice:
		if e, ok := u.Elem().Underlying().(*types.Basic); ok && e.Kind() == types.Byte {
			return jsonType{kind: nullable, elem: &jsonType{kind: text}}, nil // base64
		}
		l, err := b.wrap(list, u.Elem())
		return jsonType{kind: nullable, elem: &l}, err
	case *types.Array:
		return b.wrap(list, u.Elem())
	case *types.Map:
		if k, ok := u.Key().Underlying().(*types.Basic); !ok || k.Info()&(types.IsString|types.IsInteger) == 0 || marshals(u.Key()) {
			return jsonType{}, fmt.Errorf("a map with %s keys isn't supported", u.Key())
		}
		m, err := b.wrap(dict, u.Elem())
		return jsonType{kind: nullable, elem: &m}, err
	}
	return jsonType{}, fmt.Errorf("%s isn't supported: give it a name and list it in Types", t)
}

// wrap is a list, dict or nullable of the Go type. What may already be null
// (a pointer to a slice, any value) isn't nullable twice.
func (b *builder) wrap(k kind, elem types.Type) (jsonType, error) {
	e, err := b.typeOf(elem)
	if err != nil || k == nullable && (e.kind == nullable || e.kind == unknown) {
		return e, err
	}
	return jsonType{kind: k, elem: &e}, nil
}

// unlisted refuses a named type whose JSON its declaration doesn't show, or
// that the web app should know by name.
func (b *builder) unlisted(n *types.Named) error {
	name := goName(n)
	if marshals(n) {
		return fmt.Errorf("%s writes its own JSON: say what it is in opaque", name)
	}
	switch u := n.Underlying().(type) {
	case *types.Struct:
		return fmt.Errorf("%s has no TypeScript name: list it in Types", name)
	case *types.Basic:
		if u.Info()&types.IsString != 0 && len(constants(n.Obj().Pkg(), func(c *types.Const) bool { return types.Identical(c.Type(), n) })) > 0 {
			return fmt.Errorf("%s is a closed list of values: list it in Unions", name)
		}
	}
	return nil
}

func basic(t *types.Basic) (jsonType, error) {
	switch {
	case t.Info()&types.IsString != 0:
		return jsonType{kind: text}, nil
	case t.Info()&types.IsBoolean != 0:
		return jsonType{kind: boolean}, nil
	case t.Info()&(types.IsInteger|types.IsFloat) != 0:
		return jsonType{kind: number}, nil
	}
	return jsonType{}, fmt.Errorf("%s has no JSON", t)
}

// marshals says whether t or a pointer to it writes its own JSON.
func marshals(t types.Type) bool {
	if _, ok := t.Underlying().(*types.Interface); ok {
		return false
	}
	methods := types.NewMethodSet(types.NewPointer(t))
	return slices.ContainsFunc([]string{"MarshalJSON", "MarshalJSONTo", "MarshalText", "AppendText"}, func(name string) bool {
		return methods.Lookup(nil, name) != nil
	})
}

// goName is package.Name, as the config writes it.
func goName(n *types.Named) string {
	if n.Obj().Pkg() == nil {
		return n.Obj().Name()
	}
	return path.Base(n.Obj().Pkg().Path()) + "." + n.Obj().Name()
}
