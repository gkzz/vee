// Command docs-lint lists the diagnostic codes emitted by comparison producers.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"log"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	files := token.NewFileSet()
	err := filepath.WalkDir("internal", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && entry.Name() == "testdata" {
			return filepath.SkipDir
		}
		if !entry.Type().IsRegular() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		for node := range ast.Preorder(file) {
			lit, ok := node.(*ast.CompositeLit)
			if !ok || len(lit.Elts) == 0 {
				continue
			}
			typ := lit.Type
			if selector, ok := typ.(*ast.SelectorExpr); ok {
				typ = selector.Sel
			}
			if id, ok := typ.(*ast.Ident); !ok || id.Name != "ComparisonIssue" {
				continue
			}
			code := lit.Elts[0]
			for _, field := range lit.Elts {
				if kv, ok := field.(*ast.KeyValueExpr); ok {
					key, ok := kv.Key.(*ast.Ident)
					if !ok || key.Name != "Code" {
						continue
					}
					code = kv.Value
				}
			}
			value, ok := code.(*ast.BasicLit)
			if !ok || value.Kind != token.STRING {
				return fmt.Errorf("%s: expected a literal ComparisonIssue code", files.Position(code.Pos()))
			}
			name, err := strconv.Unquote(value.Value)
			if err != nil {
				return err
			}
			fmt.Println(name)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}
