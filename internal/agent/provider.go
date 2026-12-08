package agent

import (
	"context"
	"errors"
)

type Provider interface {
	Name() string
	Complete(ctx context.Context, prompt string) (string, error)
}

const SourceFallback = "fallback"

var (
	ErrUnavailable   = errors.New("provider is not available")
	ErrTimeout       = errors.New("provider timed out")
	ErrFailed        = errors.New("provider failed")
	ErrEmptyOutput   = errors.New("provider returned empty output")
	ErrInvalidAnswer = errors.New("answer does not match the expected JSON")
	ErrForced        = errors.New("LLM failure forced for the demo")
)
