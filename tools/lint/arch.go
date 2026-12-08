package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
)

type packageRule struct {
	Role    string   `json:"role"`
	May     []string `json:"may"`
	DenyStd []string `json:"denyStd"`
}

type archRules struct {
	Free     []string               `json:"free"`
	Packages map[string]packageRule `json:"packages"`
}

func loadArch(path string) (archRules, error) {
	var rules archRules
	data, err := os.ReadFile(path)
	if err != nil {
		return rules, fmt.Errorf("read arch rules: %w", err)
	}
	if err := json.Unmarshal(data, &rules); err != nil {
		return rules, fmt.Errorf("parse arch rules: %w", err)
	}
	return rules, nil
}

func (r archRules) check(fset *token.FileSet, file *ast.File, pkgDir, module string) []finding {
	if r.isFree(pkgDir) {
		return nil
	}
	rule, declared := r.Packages[pkgDir]
	if !declared {
		return []finding{{
			pos:  fset.Position(file.Name.Pos()),
			rule: "arch-undeclared",
			msg:  fmt.Sprintf("package %q is not declared in arch.json; give it a role and allowed imports", pkgDir),
		}}
	}
	var out []finding
	for _, spec := range file.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		if msg := rule.violation(path, module); msg != "" {
			out = append(out, finding{pos: fset.Position(spec.Pos()), rule: "arch-import", msg: fmt.Sprintf("%s (%s): %s", pkgDir, rule.Role, msg)})
		}
	}
	return out
}

func (r archRules) isFree(pkgDir string) bool {
	for _, prefix := range r.Free {
		if pkgDir == prefix || strings.HasPrefix(pkgDir, prefix+"/") {
			return true
		}
	}
	return false
}

func (p packageRule) violation(importPath, module string) string {
	if local, ok := strings.CutPrefix(importPath, module+"/"); ok {
		if slices.Contains(p.May, local) {
			return ""
		}
		return fmt.Sprintf("may not import %q", local)
	}
	if isStdlib(importPath) {
		for _, denied := range p.DenyStd {
			if importPath == denied || strings.HasPrefix(importPath, denied+"/") {
				return fmt.Sprintf("may not import stdlib %q", importPath)
			}
		}
		return ""
	}
	if slices.Contains(p.May, importPath) {
		return ""
	}
	return fmt.Sprintf("third-party %q must be listed in arch.json (log it as a decision)", importPath)
}

func isStdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}
