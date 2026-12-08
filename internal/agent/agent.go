package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/skills"
)

const DefaultTimeout = 45 * time.Second

type Config struct {
	Providers []Provider
	Timeout   time.Duration
	Logger    *slog.Logger
}

type Agent struct {
	graph     *skills.Graph
	providers []Provider
	timeout   time.Duration
	log       *slog.Logger
}

var _ app.Agent = (*Agent)(nil)

func New(graph *skills.Graph, cfg Config) *Agent {
	a := &Agent{graph: graph, providers: cfg.Providers, timeout: cfg.Timeout, log: cfg.Logger}
	if a.timeout <= 0 {
		a.timeout = DefaultTimeout
	}
	if a.log == nil {
		a.log = slog.Default()
	}
	return a
}

type task[T any] struct {
	name   string
	prompt string
	accept func(answer T) (T, []string, error)
}

type answered[T any] struct {
	value   T
	outcome app.Outcome
	ok      bool
}

func ask[T any](ctx context.Context, a *Agent, t task[T]) (answered[T], error) {
	var warnings []string
	if len(a.providers) == 0 {
		warnings = append(warnings, "no LLM provider is turned on or installed")
	}
	for _, p := range a.providers {
		value, notes, err := tryProvider(ctx, a, p, t)
		if err == nil {
			outcome := app.Outcome{Source: p.Name(), Warnings: append(warnings, notes...)}
			return answered[T]{value: value, outcome: outcome, ok: true}, nil
		}
		if ctx.Err() != nil {
			return answered[T]{}, fmt.Errorf("%s: %w", t.name, ctx.Err())
		}
		a.log.Warn("llm provider failed", "task", t.name, "provider", p.Name(), "err", err)
		warnings = append(warnings, fmt.Sprintf("%s: %v", p.Name(), err))
	}
	return answered[T]{outcome: app.Outcome{Source: SourceFallback, Degraded: true, Warnings: warnings}}, nil
}

func tryProvider[T any](ctx context.Context, a *Agent, p Provider, t task[T]) (T, []string, error) {
	var zero T
	callCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	prompt := t.prompt
	var invalid error
	for range 2 {
		out, err := a.complete(ctx, callCtx, p, prompt)
		if err != nil {
			return zero, nil, err
		}
		value, notes, err := decode(out, t.accept)
		if err == nil {
			return value, notes, nil
		}
		invalid = err
		prompt = repairPrompt(t.prompt, out, err)
	}
	return zero, nil, fmt.Errorf("%w, also after one repair: %v", ErrInvalidAnswer, invalid)
}

func (a *Agent) complete(ctx, callCtx context.Context, p Provider, prompt string) (string, error) {
	out, err := p.Complete(callCtx, prompt)
	if ctx.Err() == nil && errors.Is(callCtx.Err(), context.DeadlineExceeded) {
		return "", fmt.Errorf("%w after %s", ErrTimeout, a.timeout)
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(out) == "" {
		return "", ErrEmptyOutput
	}
	return out, nil
}

func decode[T any](out string, accept func(T) (T, []string, error)) (T, []string, error) {
	var answer T
	dec := json.NewDecoder(strings.NewReader(stripFences(out)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&answer); err != nil {
		return answer, nil, fmt.Errorf("decode JSON: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return answer, nil, errors.New("decode JSON: extra text after the JSON object")
	}
	return accept(answer)
}

func stripFences(out string) string {
	trimmed := strings.TrimSpace(out)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimPrefix(trimmed, "json")
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(trimmed), "```"))
}

func oneLine(s string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(first)
}

func limitText(s string, limit int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) <= limit {
		return s
	}
	return string([]rune(s)[:limit]) + "…"
}

func snippet(b []byte) string {
	const limit = 200
	text := oneLine(string(bytes.TrimSpace(b)))
	if len(text) > limit {
		return text[:limit] + "…"
	}
	return text
}
