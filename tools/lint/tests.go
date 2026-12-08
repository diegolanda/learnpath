package main

import (
	"go/ast"
	"go/token"
	"strings"
)

func checkTestShape(fset *token.FileSet, file *ast.File, path string) []finding {
	var out []finding
	if !strings.HasSuffix(file.Name.Name, "_test") && !strings.HasSuffix(path, "_internal_test.go") {
		out = append(out, finding{
			pos:  fset.Position(file.Name.Pos()),
			rule: "test-blackbox",
			msg:  "use package " + file.Name.Name + "_test so tests drive the public API like a user would",
		})
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil || !isTestFunc(fn) {
			continue
		}
		subtests := collectSubtests(fn.Body)
		if len(subtests) == 0 {
			out = append(out, finding{
				pos:  fset.Position(fn.Pos()),
				rule: "test-flow",
				msg:  fn.Name.Name + " must describe the flow with nested t.Run(\"given …\" / \"when …\" / \"then …\")",
			})
			continue
		}
		for _, leaf := range leaves(subtests) {
			if !hasArrangeActAssert(file, leaf) {
				out = append(out, finding{
					pos:  fset.Position(leaf.Pos()),
					rule: "test-aaa",
					msg:  "leaf subtest needs // arrange, // act, // assert markers in that order",
				})
			}
		}
	}
	return out
}

func isTestFunc(fn *ast.FuncDecl) bool {
	return fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") && fn.Type.Params.NumFields() == 1
}

func collectSubtests(root ast.Node) []*ast.FuncLit {
	var found []*ast.FuncLit
	ast.Inspect(root, func(n ast.Node) bool {
		if lit := subtestBody(n); lit != nil {
			found = append(found, lit)
		}
		return true
	})
	return found
}

func subtestBody(n ast.Node) *ast.FuncLit {
	call, ok := n.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Run" {
		return nil
	}
	lit, _ := call.Args[1].(*ast.FuncLit)
	return lit
}

func leaves(subtests []*ast.FuncLit) []*ast.FuncLit {
	var out []*ast.FuncLit
	for _, lit := range subtests {
		if len(collectSubtests(lit.Body)) == 0 {
			out = append(out, lit)
		}
	}
	return out
}

func hasArrangeActAssert(file *ast.File, lit *ast.FuncLit) bool {
	want := []string{"arrange", "act", "assert"}
	next := 0
	for _, group := range file.Comments {
		for _, c := range group.List {
			if c.Pos() < lit.Body.Lbrace || c.Pos() > lit.Body.Rbrace || next == len(want) {
				continue
			}
			match := aaaMarker.FindStringSubmatch(c.Text)
			if match != nil && strings.EqualFold(match[1], want[next]) {
				next++
			}
		}
	}
	return next == len(want)
}
