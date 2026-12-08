package main

import (
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type finding struct {
	pos  token.Position
	rule string
	msg  string
}

func (f finding) String() string {
	return fmt.Sprintf("%s:%d: [%s] %s", f.pos.Filename, f.pos.Line, f.rule, f.msg)
}

type config struct {
	root         string
	archFile     string
	commentsMode commentsMode
}

func main() {
	cfg, err := parseFlags()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	findings, err := run(cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lint:", err)
		os.Exit(2)
	}
	for _, f := range findings {
		fmt.Println(f)
	}
	if len(findings) > 0 {
		fmt.Fprintf(os.Stderr, "lint: %d finding(s)\n", len(findings))
		os.Exit(1)
	}
}

func parseFlags() (config, error) {
	var cfg config
	var mode string
	flag.StringVar(&cfg.root, "root", ".", "module root")
	flag.StringVar(&cfg.archFile, "arch", "arch.json", "architecture rules, relative to root")
	flag.StringVar(&mode, "comments", string(commentsStrict), "strict | godoc")
	flag.Parse()
	cfg.commentsMode = commentsMode(mode)
	if cfg.commentsMode != commentsStrict && cfg.commentsMode != commentsGodoc {
		return cfg, fmt.Errorf("unknown -comments mode %q", mode)
	}
	return cfg, nil
}

func run(cfg config) ([]finding, error) {
	files, err := goFiles(cfg.root)
	if err != nil {
		return nil, err
	}
	rules, err := loadArch(filepath.Join(cfg.root, cfg.archFile))
	if err != nil {
		return nil, err
	}
	module, err := modulePath(cfg.root)
	if err != nil {
		return nil, err
	}

	fset := token.NewFileSet()
	var findings []finding
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		isTest := strings.HasSuffix(path, "_test.go")
		findings = append(findings, checkComments(fset, file, isTest, cfg.commentsMode)...)
		if isTest {
			findings = append(findings, checkTestShape(fset, file, path)...)
			continue
		}
		rel, err := filepath.Rel(cfg.root, filepath.Dir(path))
		if err != nil {
			return nil, err
		}
		findings = append(findings, rules.check(fset, file, filepath.ToSlash(rel), module)...)
	}
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].pos.Filename != findings[j].pos.Filename {
			return findings[i].pos.Filename < findings[j].pos.Filename
		}
		return findings[i].pos.Line < findings[j].pos.Line
	})
	return findings, nil
}

func goFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "vendor" || name == "testdata" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") {
			out = append(out, path)
		}
		return nil
	})
	return out, err
}

func modulePath(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(name), nil
		}
	}
	return "", fmt.Errorf("go.mod has no module line")
}
