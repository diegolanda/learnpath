package agent

import (
	"sync"
	"time"
)

type breaker struct {
	cooldown time.Duration
	mu       sync.Mutex
	until    map[string]time.Time
}

func newBreaker(cooldown time.Duration) *breaker {
	return &breaker{cooldown: cooldown, until: map[string]time.Time{}}
}

func (b *breaker) trip(provider string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.until[provider] = time.Now().Add(b.cooldown)
}

func (b *breaker) openUntil(provider string) (time.Time, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	until, ok := b.until[provider]
	if !ok {
		return time.Time{}, false
	}
	if time.Now().After(until) {
		delete(b.until, provider)
		return time.Time{}, false
	}
	return until, true
}
