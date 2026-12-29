package lsp

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type declKey struct {
	pkg  string
	name string
}

type declNode struct {
	pkg      string
	name     string
	file     string
	recvType string
	imports  map[string]string
	node     ast.Node
}

type parsedFile struct {
	relPath string
	pkgDir  string
	pkgName string
	isTest  bool
	file    *ast.File
	imports map[string]string
}

func TestNoDeadCode(t *testing.T) {
	repoRoot := filepath.Join("..", "..")
	modPath := readModulePath(t, repoRoot)

	fset := token.NewFileSet()
	var files []*parsedFile
	pkgNames := make(map[string]string)

	for _, rootDir := range []string{"cmd", "internal"} {
		absDir := filepath.Join(repoRoot, rootDir)
		err := filepath.WalkDir(absDir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			rel, err := filepath.Rel(repoRoot, path)
			if err != nil {
				return err
			}
			relPath := filepath.ToSlash(rel)
			pkgDir := filepath.ToSlash(filepath.Dir(rel))
			isTest := strings.HasSuffix(relPath, "_test.go")

			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			if !isTest && (pkgDir == "internal" || strings.HasPrefix(pkgDir, "internal/")) && len(f.Decls) == 0 {
				t.Errorf("empty Go file: %s", relPath)
			}
			if !isTest && !strings.HasSuffix(f.Name.Name, "_test") {
				pkgNames[pkgDir] = f.Name.Name
			}
			files = append(files, &parsedFile{
				relPath: relPath,
				pkgDir:  pkgDir,
				pkgName: f.Name.Name,
				isTest:  isTest,
				file:    f,
			})
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", rootDir, err)
		}
	}

	topDecls := make(map[declKey]*declNode)
	var methods []*declNode
	type scanItem struct {
		pkg     string
		samePkg bool
		imports map[string]string
		node    ast.Node
	}
	var queue []scanItem

	for _, pf := range files {
		pf.imports = make(map[string]string)
		for _, imp := range pf.file.Imports {
			impPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil || !strings.HasPrefix(impPath, modPath+"/") {
				continue
			}
			targetPkg := strings.TrimPrefix(impPath, modPath+"/")
			localName := pkgNames[targetPkg]
			if localName == "" {
				localName = filepath.Base(targetPkg)
			}
			if imp.Name != nil {
				if imp.Name.Name == "_" || imp.Name.Name == "." {
					continue
				}
				localName = imp.Name.Name
			}
			pf.imports[localName] = targetPkg
		}

		if pf.relPath == "internal/lsp/deadcode_test.go" {
			continue
		}

		if pf.isTest || pf.pkgDir == "cmd" || strings.HasPrefix(pf.pkgDir, "cmd/") {
			samePkg := !strings.HasSuffix(pf.pkgName, "_test")
			for _, decl := range pf.file.Decls {
				queue = append(queue, scanItem{
					pkg:     pf.pkgDir,
					samePkg: samePkg,
					imports: pf.imports,
					node:    decl,
				})
			}
			continue
		}

		for _, decl := range pf.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Name.Name == "_" {
					continue
				}
				if d.Recv != nil && len(d.Recv.List) > 0 {
					methods = append(methods, &declNode{
						pkg:      pf.pkgDir,
						name:     d.Name.Name,
						file:     pf.relPath,
						recvType: recvTypeName(d.Recv.List[0].Type),
						imports:  pf.imports,
						node:     d,
					})
					continue
				}
				if d.Name.Name == "init" || d.Name.Name == "main" {
					queue = append(queue, scanItem{
						pkg:     pf.pkgDir,
						samePkg: true,
						imports: pf.imports,
						node:    d,
					})
					continue
				}
				key := declKey{pkg: pf.pkgDir, name: d.Name.Name}
				topDecls[key] = &declNode{
					pkg:     pf.pkgDir,
					name:    d.Name.Name,
					file:    pf.relPath,
					imports: pf.imports,
					node:    d,
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						if s.Name.Name == "_" {
							continue
						}
						key := declKey{pkg: pf.pkgDir, name: s.Name.Name}
						topDecls[key] = &declNode{
							pkg:     pf.pkgDir,
							name:    s.Name.Name,
							file:    pf.relPath,
							imports: pf.imports,
							node:    s,
						}
					case *ast.ValueSpec:
						for _, ident := range s.Names {
							if ident.Name == "_" {
								continue
							}
							key := declKey{pkg: pf.pkgDir, name: ident.Name}
							topDecls[key] = &declNode{
								pkg:     pf.pkgDir,
								name:    ident.Name,
								file:    pf.relPath,
								imports: pf.imports,
								node:    s,
							}
						}
					}
				}
			}
		}
	}

	reachableTop := make(map[declKey]bool)
	reachableMethod := make([]bool, len(methods))
	usedSelectors := make(map[string]bool)

	markTop := func(key declKey) {
		if reachableTop[key] {
			return
		}
		dn, ok := topDecls[key]
		if !ok {
			return
		}
		reachableTop[key] = true
		queue = append(queue, scanItem{
			pkg:     dn.pkg,
			samePkg: true,
			imports: dn.imports,
			node:    dn.node,
		})
	}

	scan := func(item scanItem) {
		var walk func(ast.Node) bool
		walk = func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				usedSelectors[x.Sel.Name] = true
				if id, ok := x.X.(*ast.Ident); ok {
					if targetPkg, ok := item.imports[id.Name]; ok {
						markTop(declKey{pkg: targetPkg, name: x.Sel.Name})
						return false
					}
				}
				ast.Inspect(x.X, walk)
				return false
			case *ast.Ident:
				if item.samePkg {
					markTop(declKey{pkg: item.pkg, name: x.Name})
				}
			}
			return true
		}
		ast.Inspect(item.node, walk)
	}

	for len(queue) > 0 {
		for len(queue) > 0 {
			item := queue[0]
			queue = queue[1:]
			scan(item)
		}
		for i, m := range methods {
			if reachableMethod[i] {
				continue
			}
			if reachableTop[declKey{pkg: m.pkg, name: m.recvType}] && usedSelectors[m.name] {
				reachableMethod[i] = true
				queue = append(queue, scanItem{
					pkg:     m.pkg,
					samePkg: true,
					imports: m.imports,
					node:    m.node,
				})
			}
		}
	}

	var dead []string
	for key, dn := range topDecls {
		if !reachableTop[key] {
			dead = append(dead, dn.file+": "+dn.name)
		}
	}
	for i, m := range methods {
		if !reachableMethod[i] {
			dead = append(dead, m.file+": ("+m.recvType+")."+m.name)
		}
	}
	slices.Sort(dead)
	for _, entry := range dead {
		t.Errorf("unreachable declaration: %s", entry)
	}
}

func readModulePath(t *testing.T, repoRoot string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			return fields[1]
		}
	}
	t.Fatal("module directive not found in go.mod")
	return ""
}

func recvTypeName(expr ast.Expr) string {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}
