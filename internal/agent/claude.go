package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
)

type ClaudeCLI struct {
	Binary string
	Model  string
}

type claudeResult struct {
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
}

func (c ClaudeCLI) Name() string { return "claude" }

func (c ClaudeCLI) Complete(ctx context.Context, prompt string) (string, error) {
	args := []string{"-p", "--output-format", "json", "--tools", "", "--no-session-persistence"}
	if c.Model != "" {
		args = append(args, "--model", c.Model)
	}
	out, err := runCLI(ctx, c.binary(), args, prompt)
	if err != nil {
		return "", err
	}
	if len(bytes.TrimSpace(out)) == 0 {
		return "", ErrEmptyOutput
	}
	var res claudeResult
	if err := json.Unmarshal(out, &res); err != nil {
		return "", fmt.Errorf("%w: read claude JSON result: %v", ErrFailed, err)
	}
	if res.IsError {
		return "", fmt.Errorf("%w: claude reported an error: %s", ErrFailed, snippet([]byte(res.Result)))
	}
	if len(res.StructuredOutput) > 0 && string(res.StructuredOutput) != "null" {
		return string(res.StructuredOutput), nil
	}
	return res.Result, nil
}

func (c ClaudeCLI) binary() string {
	if c.Binary == "" {
		return "claude"
	}
	return c.Binary
}
