package web_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
	"github.com/diegolanda/learnpath/internal/web"
)

const (
	learnerID   = "demo"
	backendGoal = "Backend engineer in Go building APIs"
	pythonGoal  = "Python developer building REST APIs"
)

type memoryStore struct {
	mu       sync.Mutex
	profiles map[string]profile.Profile
	broken   error
}

func (s *memoryStore) Load(_ context.Context, id string) (profile.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.broken != nil {
		return profile.Profile{}, s.broken
	}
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
	if s.broken != nil {
		return profile.Profile{}, s.broken
	}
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
	outcome app.Outcome
	goals   map[string][]profile.Target
	brief   app.Brief
	check   app.DoneCheck
}

func (a *fakeAgent) ResolveGoal(_ context.Context, _ profile.GoalKind, text string) (app.GoalProposal, error) {
	out := app.GoalProposal{Outcome: a.outcome}
	for _, t := range a.goals[text] {
		out.Targets = append(out.Targets, app.ProposedTarget{Target: t, Reason: "invented reason for " + text})
	}
	return out, nil
}

func (a *fakeAgent) Assess(context.Context, app.Signals) (app.Assessment, error) {
	return app.Assessment{Outcome: a.outcome}, nil
}

func (a *fakeAgent) StepBrief(context.Context, path.Step, profile.Profile, profile.WorkingStyle) (app.Brief, error) {
	b := a.brief
	b.Outcome = a.outcome
	return b, nil
}

func (a *fakeAgent) CheckDone(context.Context, path.Step, string) (app.DoneCheck, error) {
	c := a.check
	c.Outcome = a.outcome
	return c, nil
}

type site struct {
	t       *testing.T
	graph   *skills.Graph
	handler http.Handler
	agent   *fakeAgent
	store   *memoryStore
}

func newSite(t *testing.T, degraded bool) site {
	t.Helper()
	graph, err := skills.Load()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	s := site{t: t, graph: graph}
	outcome := app.Outcome{Source: "claude"}
	if degraded {
		outcome = app.Outcome{Source: "fallback", Degraded: true, Warnings: []string{"claude: timed out after 45s"}}
	}
	s.agent = &fakeAgent{
		outcome: outcome,
		goals: map[string][]profile.Target{
			backendGoal: {profile.TargetAtDefaultLevel(s.id("Golang")), profile.TargetAtDefaultLevel(s.id("REST API"))},
			pythonGoal:  {profile.TargetAtDefaultLevel(s.id("Python")), profile.TargetAtDefaultLevel(s.id("REST API"))},
		},
		brief: app.Brief{Learn: []string{"net/http routing"}, Practice: "Ship a bookmarks API with httptest", DoneWhen: "CRUD endpoints pass tests"},
	}
	s.store = &memoryStore{profiles: map[string]profile.Profile{}}
	svc := app.NewService(graph, s.store, s.agent, app.Sources{})
	server, err := web.New(web.Config{App: svc, Graph: graph, ProfileID: learnerID, ProfileLabel: "invented demo profile", Providers: []string{"claude"}})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	s.handler = server
	return s
}

func (s site) id(name string) skills.ID {
	s.t.Helper()
	sk, ok := s.graph.FindByName(name)
	if !ok {
		s.t.Fatalf("skill %q not in catalog", name)
	}
	return sk.ID
}

type response struct {
	code   int
	body   string
	header http.Header
}

func (s site) do(req *http.Request) response {
	s.t.Helper()
	if req.Host == "example.com" {
		req.Host = "localhost:8080"
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	body, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		s.t.Fatalf("read body: %v", err)
	}
	return response{code: rec.Code, body: string(body), header: rec.Result().Header}
}

func (s site) get(target string) response {
	s.t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("HX-Request", "true")
	return s.do(req)
}

func (s site) post(target string, form url.Values) response {
	s.t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	return s.do(req)
}

func (s site) api(method, target, body string) response {
	s.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return s.do(req)
}

func (s site) setGoal(text string) response {
	s.t.Helper()
	res := s.post("/goal", url.Values{"kind": {"role"}, "text": {text}})
	if res.code != http.StatusOK {
		s.t.Fatalf("set goal: %d %s", res.code, res.body)
	}
	return res
}

func mustNotContain(t *testing.T, res response, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(res.body, part) {
			t.Fatalf("response %d contains %q:\n%s", res.code, part, res.body)
		}
	}
}

func mustContain(t *testing.T, res response, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(res.body, part) {
			t.Fatalf("response %d does not contain %q:\n%s", res.code, part, res.body)
		}
	}
}

func confirmAction(t *testing.T, res response) string {
	t.Helper()
	before, _, ok := strings.Cut(res.body, "Confirm done")
	if !ok {
		t.Fatalf("no Confirm done button in:\n%s", res.body)
	}
	_, action, ok := strings.Cut(before[strings.LastIndex(before, "<button"):], `formaction="`)
	if !ok {
		t.Fatalf("Confirm done has no formaction:\n%s", res.body)
	}
	action, _, _ = strings.Cut(action, `"`)
	return action
}
