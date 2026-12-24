package apitypes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// listed is what `go list` says about a package.
type listed struct {
	ImportPath string
	Dir        string
	GoFiles    []string
	Export     string
	Module     *struct{ Main bool }
}

// source is the module's own packages, type-checked from source, and by name
// (issues, not internal/issues) for the config to refer to.
type source struct {
	fset     *token.FileSet
	listed   map[string]*listed
	compiled types.Importer // every other package, from its export data
	packages map[string]*types.Package
	byName   map[string]*types.Package
	docs     map[token.Pos]string    // a type's or field's comment, by the position of its name
	values   map[*types.Var]ast.Expr // package variables' initial values
	infos    map[*types.Package]*types.Info
}

// loadSource type-checks the packages in dirs (from root) and the module's
// packages they import.
func loadSource(root string, dirs []string) (*source, error) {
	all, err := goList(root, dirs)
	if err != nil {
		return nil, err
	}
	s := &source{
		fset: token.NewFileSet(), listed: all,
		packages: map[string]*types.Package{}, byName: map[string]*types.Package{},
		docs: map[token.Pos]string{}, values: map[*types.Var]ast.Expr{}, infos: map[*types.Package]*types.Info{},
	}
	s.compiled = importer.ForCompiler(s.fset, "gc", func(p string) (io.ReadCloser, error) {
		l := all[p]
		if l == nil || l.Export == "" {
			return nil, fmt.Errorf("no export data for %s", p)
		}
		return os.Open(l.Export)
	})
	for p, l := range all {
		if l.Module == nil || !l.Module.Main {
			continue
		}
		pkg, err := s.Import(p)
		if err != nil {
			return nil, err
		}
		name := path.Base(p)
		if other := s.byName[name]; other != nil {
			return nil, fmt.Errorf("two packages are called %s: %s and %s", name, other.Path(), p)
		}
		s.byName[name] = pkg
	}
	return s, nil
}

// goList runs go list with the build settings of the shipped binary.
func goList(root string, dirs []string) (map[string]*listed, error) {
	args := []string{"list", "-deps", "-export", "-json=ImportPath,Dir,GoFiles,Export,Module"}
	for _, d := range dirs {
		args = append(args, "./"+d)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, strings.TrimSpace(stderr.String()))
	}
	all := map[string]*listed{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		l := &listed{}
		if err := dec.Decode(l); errors.Is(err, io.EOF) {
			return all, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		all[l.ImportPath] = l
	}
}

// Import is types.Importer: the module's packages come from source, so a type
// is the same one wherever it is used.
func (s *source) Import(p string) (*types.Package, error) {
	if p == "unsafe" {
		return types.Unsafe, nil
	}
	if pkg := s.packages[p]; pkg != nil {
		return pkg, nil
	}
	l := s.listed[p]
	if l == nil || l.Module == nil || !l.Module.Main {
		return s.compiled.Import(p)
	}
	var files []*ast.File
	for _, name := range l.GoFiles {
		f, err := parser.ParseFile(s.fset, filepath.Join(l.Dir, name), nil, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: s, IgnoreFuncBodies: true}
	pkg, err := conf.Check(p, s.fset, files, info)
	if err != nil {
		return nil, fmt.Errorf("type-check %s: %w", p, err)
	}
	s.packages[p], s.infos[pkg] = pkg, info
	for _, f := range files {
		s.index(f, info)
	}
	return pkg, nil
}

// index keeps the comments of a file's types and fields, and its package
// variables' values.
func (s *source) index(f *ast.File, info *types.Info) {
	for _, d := range f.Decls {
		gen, ok := d.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gen.Specs {
			switch spec := spec.(type) {
			case *ast.TypeSpec:
				doc := spec.Doc
				if doc == nil && len(gen.Specs) == 1 {
					doc = gen.Doc
				}
				s.docs[spec.Name.Pos()] = comment(doc, spec.Comment)
				if st, ok := spec.Type.(*ast.StructType); ok {
					for _, field := range st.Fields.List {
						for _, name := range field.Names {
							s.docs[name.Pos()] = comment(field.Doc, field.Comment)
						}
					}
				}
			case *ast.ValueSpec:
				for i, name := range spec.Names {
					if v, ok := info.Defs[name].(*types.Var); ok && i < len(spec.Values) {
						s.values[v] = spec.Values[i]
					}
				}
			}
		}
	}
}

// comment is the text above a declaration, or else the one after it.
func comment(above, after *ast.CommentGroup) string {
	if t := strings.TrimSpace(above.Text()); t != "" {
		return t
	}
	return strings.TrimSpace(after.Text())
}
