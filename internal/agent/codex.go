package agent

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type CodexCLI struct {
	Binary string
	Model  string
}

func (c CodexCLI) Name() string { return "codex" }

func (c CodexCLI) Complete(ctx context.Context, prompt string) (string, error) {
	answerDir, err := os.MkdirTemp("", "learnpath-codex-*")
	if err != nil {
		return "", fmt.Errorf("%w: create codex answer directory: %v", ErrFailed, err)
	}
	defer os.RemoveAll(answerDir)
	answerFile := filepath.Join(answerDir, "answer.txt")
	args := []string{"exec", "--ephemeral", "--sandbox", "read-only", "--skip-git-repo-check", "--color", "never", "-o", answerFile}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	if _, err := runCLI(ctx, c.binary(), append(args, "-"), prompt); err != nil {
		return "", err
	}
	out, err := os.ReadFile(answerFile)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && strings.TrimSpace(string(out)) == "") {
		return "", ErrEmptyOutput
	}
	if err != nil {
		return "", fmt.Errorf("%w: read codex answer: %v", ErrFailed, err)
	}
	return string(out), nil
}

func (c CodexCLI) binary() string {
	if c.Binary == "" {
		return "codex"
	}
	return c.Binary
}
