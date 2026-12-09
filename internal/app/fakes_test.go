package app_test

import (
	"context"
	"sync"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const learnerID = "learner-1"

type memoryStore struct {
	mu       sync.Mutex
	profiles map[string]profile.Profile
}

func newMemoryStore() *memoryStore {
	return &memoryStore{profiles: map[string]profile.Profile{}}
}

func (s *memoryStore) Load(_ context.Context, id string) (profile.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.profiles[id]
	if !ok {
		return profile.Profile{}, app.ErrProfileNotFound
	}
	return p, nil
}

func (s *memoryStore) Save(ctx context.Context, p profile.Profile) error {
	_, err := s.Update(ctx, p.ID, func(profile.Profile) (profile.Profile, error) { return p, nil })
	return err
}

func (s *memoryStore) Update(_ context.Context, id string, change func(profile.Profile) (profile.Profile, error)) (profile.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.profiles[id]
	if !ok {
		current = profile.New(id)
	}
	next, err := change(current)
	if err != nil {
		return profile.Profile{}, err
	}
	if err := next.Validate(); err != nil {
		return profile.Profile{}, err
	}
	s.profiles[id] = next
	return next, nil
}

func (s *memoryStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.profiles, id)
	return nil
}

type fakeAgent struct {
	mu         sync.Mutex
	goals      map[string]app.GoalProposal
	brief      app.Brief
	check      app.DoneCheck
	goalCalls  int
	briefCalls int
	checkCalls int
	briefSteps []path.Step
	briefStyle []profile.WorkingStyle
	assessment app.Assessment
	assessed   []app.Signals
}

func (a *fakeAgent) ResolveGoal(_ context.Context, _ profile.GoalKind, text string) (app.GoalProposal, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.goalCalls++
	return a.goals[text], nil
}

func (a *fakeAgent) Assess(_ context.Context, signals app.Signals) (app.Assessment, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.assessed = append(a.assessed, signals)
	return a.assessment, nil
}

func (a *fakeAgent) StepBrief(_ context.Context, step path.Step, _ profile.Profile, style profile.WorkingStyle) (app.Brief, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.briefCalls++
	a.briefSteps = append(a.briefSteps, step)
	a.briefStyle = append(a.briefStyle, style)
	return a.brief, nil
}

func (a *fakeAgent) CheckDone(context.Context, path.Step, string) (app.DoneCheck, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checkCalls++
	return a.check, nil
}

type catalog struct {
	graph *skills.Graph
	t     *testing.T
}

func loadCatalog(t *testing.T) catalog {
	t.Helper()
	graph, err := skills.Load()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return catalog{graph: graph, t: t}
}

func (c catalog) id(name string) skills.ID {
	c.t.Helper()
	s, ok := c.graph.FindByName(name)
	if !ok {
		c.t.Fatalf("skill %q not in catalog", name)
	}
	return s.ID
}

func (c catalog) unknownID() skills.ID {
	id := skills.ID(900000)
	for {
		if _, ok := c.graph.ByID(id); !ok {
			return id
		}
		id++
	}
}

func proposal(targets ...profile.Target) app.GoalProposal {
	out := app.GoalProposal{Outcome: app.Outcome{Source: "fake"}}
	for _, t := range targets {
		out.Targets = append(out.Targets, app.ProposedTarget{Target: t, Reason: "invented for the test"})
	}
	return out
}

func newService(c catalog, agent *fakeAgent) (*app.Service, *memoryStore) {
	store := newMemoryStore()
	return app.NewService(c.graph, store, agent, app.Sources{}), store
}

func stepIDs(steps []path.Step) []skills.ID {
	ids := make([]skills.ID, 0, len(steps))
	for _, s := range steps {
		ids = append(ids, s.SkillID)
	}
	return ids
}

func mustProfile(t *testing.T, svc *app.Service) profile.Profile {
	t.Helper()
	p, err := svc.Profile(context.Background(), learnerID)
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	return p
}

func mustGap(t *testing.T, svc *app.Service) []gap.Item {
	t.Helper()
	items, err := svc.Gap(context.Background(), learnerID)
	if err != nil {
		t.Fatalf("gap: %v", err)
	}
	return items
}

func mustPath(t *testing.T, svc *app.Service) app.Plan {
	t.Helper()
	plan, err := svc.Path(context.Background(), learnerID)
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	return plan
}

func (a *fakeAgent) calls() (goals, briefs, checks int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.goalCalls, a.briefCalls, a.checkCalls
}

func (a *fakeAgent) Ping(context.Context) (app.Outcome, error) {
	return app.Outcome{Source: "claude"}, nil
}

func (a *fakeAgent) UseRulesOnly(bool) {}
