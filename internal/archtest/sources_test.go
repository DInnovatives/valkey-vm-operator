package archtest

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// sources type-checks packages one after the other. It is the importer for the
// later ones.
type sources struct {
	t      *testing.T
	fset   *token.FileSet
	ours   map[string]*types.Package
	export map[string]string // import path of another module's package: its export data file
	others types.Importer
}

func newSources(t *testing.T) *sources {
	s := &sources{t: t, fset: token.NewFileSet(), ours: map[string]*types.Package{}, export: map[string]string{}}
	s.others = importer.ForCompiler(s.fset, "gc", func(p string) (io.ReadCloser, error) {
		file, ok := s.export[p]
		if !ok {
			return nil, fmt.Errorf("no export data for %s", p)
		}
		return os.Open(file)
	})
	return s
}

func (s *sources) Import(p string) (*types.Package, error) {
	if strings.HasPrefix(p, root) {
		if ours, ok := s.ours[p]; ok {
			return ours, nil
		}
		return nil, fmt.Errorf("%s is not loaded yet", p)
	}
	return s.others.Import(p)
}

func (s *sources) parse(name string, src any) *ast.File {
	s.t.Helper()
	f, err := parser.ParseFile(s.fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		s.t.Fatal(err)
	}
	return f
}

func (s *sources) typeCheck(importPath string, files []*ast.File) pkg {
	s.t.Helper()
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	p, err := (&types.Config{Importer: s}).Check(importPath, s.fset, files, info)
	if err != nil {
		s.t.Fatal(err)
	}
	s.ours[importPath] = p
	return pkg{path: importPath, fset: s.fset, files: files, info: info}
}

// add puts a hand-made package of ours in place.
func (s *sources) add(dir, file, src string) {
	s.t.Helper()
	s.typeCheck(mod+dir, []*ast.File{s.parse(filepath.Join(dir, file), src)})
}

// check type-checks one hand-made file that uses the added packages. The
// package it replaces, if any, is put back.
func (s *sources) check(dir, file, body string) pkg {
	s.t.Helper()
	var head strings.Builder
	fmt.Fprintf(&head, "package %s\n", path.Base(dir))
	for p := range s.ours {
		if name := path.Base(p); strings.Contains(body, name+".") {
			fmt.Fprintf(&head, "import %q\n", p)
		}
	}
	old, had := s.ours[mod+dir]
	defer func() {
		delete(s.ours, mod+dir)
		if had {
			s.ours[mod+dir] = old
		}
	}()
	return s.typeCheck(mod+dir, []*ast.File{s.parse(filepath.Join(dir, file), head.String()+body)})
}
