package main

import (
	"go/ast"
	"go/token"
	"regexp"
	"strings"
)

type commentsMode string

const (
	commentsStrict commentsMode = "strict"
	commentsGodoc  commentsMode = "godoc"
)

var aaaMarker = regexp.MustCompile(`(?i)^//\s*(arrange|act|assert)\s*$`)

func checkComments(fset *token.FileSet, file *ast.File, isTest bool, mode commentsMode) []finding {
	docs := map[*ast.CommentGroup]bool{}
	if mode == commentsGodoc {
		docs = exportedDocGroups(file)
	}
	var out []finding
	for _, group := range file.Comments {
		if docs[group] && len(group.List) == 1 && strings.HasPrefix(group.List[0].Text, "//") {
			continue
		}
		for _, c := range group.List {
			if isDirective(c.Text) || (isTest && aaaMarker.MatchString(c.Text)) {
				continue
			}
			out = append(out, finding{
				pos:  fset.Position(c.Pos()),
				rule: "no-comments",
				msg:  "remove the comment; move the intent into a name, a type or a smaller function",
			})
		}
	}
	return out
}

func isDirective(text string) bool {
	return strings.HasPrefix(text, "//go:") || strings.HasPrefix(text, "//line ")
}

func exportedDocGroups(file *ast.File) map[*ast.CommentGroup]bool {
	docs := map[*ast.CommentGroup]bool{}
	if file.Doc != nil {
		docs[file.Doc] = true
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Doc != nil && d.Name.IsExported() {
				docs[d.Doc] = true
			}
		case *ast.GenDecl:
			if d.Doc != nil && genDeclExports(d) {
				docs[d.Doc] = true
			}
			for _, spec := range d.Specs {
				if doc := exportedSpecDoc(spec); doc != nil {
					docs[doc] = true
				}
			}
		}
	}
	return docs
}

func genDeclExports(d *ast.GenDecl) bool {
	for _, spec := range d.Specs {
		if specExported(spec) {
			return true
		}
	}
	return false
}

func exportedSpecDoc(spec ast.Spec) *ast.CommentGroup {
	if !specExported(spec) {
		return nil
	}
	switch s := spec.(type) {
	case *ast.TypeSpec:
		return s.Doc
	case *ast.ValueSpec:
		return s.Doc
	}
	return nil
}

func specExported(spec ast.Spec) bool {
	switch s := spec.(type) {
	case *ast.TypeSpec:
		return s.Name.IsExported()
	case *ast.ValueSpec:
		for _, n := range s.Names {
			if n.IsExported() {
				return true
			}
		}
	}
	return false
}
