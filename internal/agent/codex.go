package agent

import (
	"context"
	"fmt"
	"os"
)

type CodexCLI struct {
	Binary string
	Model  string
}

func (c CodexCLI) Name() string { return "codex" }

func (c CodexCLI) Complete(ctx context.Context, prompt string) (string, error) {
	answer, err := os.CreateTemp("", "learnpath-codex-*.txt")
	if err != nil {
		return "", fmt.Errorf("%w: create codex answer file: %v", ErrFailed, err)
	}
	answer.Close()
	defer os.Remove(answer.Name())
	args := []string{"exec", "--ephemeral", "--sandbox", "read-only", "--skip-git-repo-check", "--color", "never", "-o", answer.Name()}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	if _, err := runCLI(ctx, c.binary(), append(args, "-"), prompt); err != nil {
		return "", err
	}
	out, err := os.ReadFile(answer.Name())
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
