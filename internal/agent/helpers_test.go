package agent_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/diegolanda/learnpath/internal/agent"
	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/skills"
)

const testTimeout = 300 * time.Millisecond

type reply struct {
	out  string
	err  error
	hang bool
}

type fakeProvider struct {
	name    string
	replies []reply
	always  error
	mu      sync.Mutex
	prompts []string
}

func scripted(name string, replies ...reply) *fakeProvider {
	return &fakeProvider{name: name, replies: replies}
}

func broken(name string) *fakeProvider {
	return &fakeProvider{name: name, always: agent.ErrFailed}
}

func (f *fakeProvider) Name() string { return f.name }

func (f *fakeProvider) Complete(ctx context.Context, prompt string) (string, error) {
	f.mu.Lock()
	f.prompts = append(f.prompts, prompt)
	if len(f.replies) == 0 {
		f.mu.Unlock()
		if f.always != nil {
			return "", f.always
		}
		return "", errors.New("fake provider has no scripted reply")
	}
	r := f.replies[0]
	f.replies = f.replies[1:]
	f.mu.Unlock()
	if r.hang {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return r.out, r.err
}

func (f *fakeProvider) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.prompts)
}

func newAgent(graph *skills.Graph, providers ...agent.Provider) *agent.Agent {
	return newAgentWith(graph, agent.Config{Providers: providers, Timeout: testTimeout})
}

func newAgentWith(graph *skills.Graph, cfg agent.Config) *agent.Agent {
	cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	return agent.New(graph, cfg)
}

func loadCatalog(t *testing.T) *skills.Graph {
	t.Helper()
	g, err := skills.Load()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return g
}

func find(t *testing.T, g *skills.Graph, name string) skills.ID {
	t.Helper()
	s, ok := g.FindByName(name)
	if !ok {
		t.Fatalf("skill %q is not in the catalog", name)
	}
	return s.ID
}

func hasWarning(o app.Outcome, part string) bool {
	for _, w := range o.Warnings {
		if strings.Contains(w, part) {
			return true
		}
	}
	return false
}

func targetIDs(p app.GoalProposal) []skills.ID {
	ids := make([]skills.ID, 0, len(p.Targets))
	for _, t := range p.Targets {
		ids = append(ids, t.SkillID)
	}
	return ids
}
