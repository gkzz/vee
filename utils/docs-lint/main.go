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
		codes, err := collectComparisonIssueCodes(path, nil)
		if err != nil {
			return err
		}
		for _, code := range codes {
			fmt.Println(code)
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
}

func collectComparisonIssueCodes(path string, src any) ([]string, error) {
	files := token.NewFileSet()
	var codes []string
	file, err := parser.ParseFile(files, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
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
		id, ok := typ.(*ast.Ident)
		if !ok {
			continue
		}
		managerIssue := file.Name.Name == "manager" && id.Name == "Issue"
		if id.Name != "ComparisonIssue" && !managerIssue {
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
			return nil, fmt.Errorf("%s: expected a literal %s code", files.Position(code.Pos()), id.Name)
		}
		name, err := strconv.Unquote(value.Value)
		if err != nil {
			return nil, err
		}
		codes = append(codes, name)
	}
	return codes, nil
}
