package github

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type repo struct {
	Name  string `json:"name"`
	Owner struct {
		Login string `json:"login"`
	} `json:"owner"`
	Fork          bool      `json:"fork"`
	Private       bool      `json:"private"`
	DefaultBranch string    `json:"default_branch"`
	CreatedAt     time.Time `json:"created_at"`
	PushedAt      time.Time `json:"pushed_at"`
}

type tree struct {
	Truncated bool `json:"truncated"`
	Tree      []struct {
		Path string `json:"path"`
		Type string `json:"type"`
	} `json:"tree"`
}

func (t tree) files() []string {
	files := make([]string, 0, len(t.Tree))
	for _, entry := range t.Tree {
		if entry.Type == "blob" {
			files = append(files, entry.Path)
		}
	}
	return files
}

type commit struct {
	Commit struct {
		Message   string `json:"message"`
		Committer struct {
			Date time.Time `json:"date"`
		} `json:"committer"`
	} `json:"commit"`
}

type fileContent struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

func (f fileContent) text() (string, error) {
	if f.Encoding != "base64" {
		return "", fmt.Errorf("file encoding %q is not base64", f.Encoding)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(f.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("decode file: %w", err)
	}
	return string(raw), nil
}

type packageJSON struct {
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

func (p packageJSON) names() []string {
	names := make([]string, 0, len(p.Dependencies)+len(p.DevDependencies))
	for name := range p.Dependencies {
		names = append(names, name)
	}
	for name := range p.DevDependencies {
		names = append(names, name)
	}
	return names
}

type user struct {
	Login string `json:"login"`
}

func decodeInto(body []byte, into any) error {
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("read GitHub answer: %w", err)
	}
	return nil
}
