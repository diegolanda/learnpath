package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
)

const defaultCacheSize = 256

type answerCache struct {
	mu      sync.Mutex
	limit   int
	entries map[string]any
}

func newAnswerCache(limit int) *answerCache {
	return &answerCache{limit: limit, entries: map[string]any{}}
}

func (c *answerCache) get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.entries[key]
	return v, ok
}

func (c *answerCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}

func (c *answerCache) put(key string, v any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.entries[key]; !ok && len(c.entries) >= c.limit {
		for evicted := range c.entries {
			delete(c.entries, evicted)
			break
		}
	}
	c.entries[key] = v
}

type cacheable[T any] interface {
	degraded() bool
	copied() T
}

func cached[T cacheable[T]](c *answerCache, key string, ask func() (T, error)) (T, error) {
	if v, ok := c.get(key); ok {
		if answer, ok := v.(T); ok {
			return answer.copied(), nil
		}
	}
	answer, err := ask()
	if err != nil {
		var zero T
		return zero, err
	}
	if !answer.degraded() {
		c.put(key, answer.copied())
	}
	return answer, nil
}

func (o Outcome) degraded() bool {
	return o.Degraded
}

func (o Outcome) copied() Outcome {
	o.Warnings = slices.Clone(o.Warnings)
	return o
}

func (p GoalProposal) copied() GoalProposal {
	p.Targets = slices.Clone(p.Targets)
	p.Outcome = p.Outcome.copied()
	return p
}

func (b Brief) copied() Brief {
	b.Learn = slices.Clone(b.Learn)
	b.Outcome = b.Outcome.copied()
	return b
}

func goalKey(kind profile.GoalKind, text string) string {
	return digest("goal", string(kind), text)
}

func briefKey(step path.Step, learner profile.Profile, style profile.WorkingStyle) string {
	return digest("brief", fmt.Sprintf("%+v", step), fmt.Sprintf("%v", learner.Skills), learner.Goal.Text, fmt.Sprintf("%+v", style))
}

func digest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
