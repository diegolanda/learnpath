package web

import (
	"net/http"
	"net/url"

	"github.com/diegolanda/learnpath/internal/app"
)

const (
	stepAI = iota + 1
	stepEvidence
	stepGoal
	stepDashboard
)

var stepPaths = map[int]string{
	stepAI:        "/setup/ai",
	stepEvidence:  "/setup/evidence",
	stepGoal:      "/setup/goal",
	stepDashboard: "/dashboard",
}

type stepLink struct {
	Number  int
	Title   string
	Path    string
	Current bool
	Done    bool
}

var stepTitles = []string{"Connect your AI", "Add your evidence", "Set your goal", "Dashboard"}

type agentView struct {
	ClaudeCLI bool
	CodexCLI  bool
	APIKeySet bool
	RulesOnly bool
}

func stepFromPath(path string) int {
	for step, p := range stepPaths {
		if p == path {
			return step
		}
	}
	return 0
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	b, err := s.board(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, stepPaths[s.firstStep(b)], http.StatusSeeOther)
}

func (s *Server) firstStep(b boardView) int {
	switch {
	case len(b.Skills) > 0 && b.Goal.Has:
		return stepDashboard
	case !s.aiChosen():
		return stepAI
	case len(b.Skills) == 0:
		return stepEvidence
	default:
		return stepGoal
	}
}

type sections struct {
	Profile     bool
	Imports     bool
	Style       bool
	GoalSection bool
	Goal        bool
	Gap         bool
	Path        bool
}

func sectionsFor(step int) sections {
	switch step {
	case stepAI:
		return sections{}
	case stepEvidence:
		return sections{Profile: true, Imports: true}
	case stepGoal:
		return sections{GoalSection: true, Goal: true}
	case stepDashboard:
		return sections{Profile: true, Style: true, GoalSection: true, Gap: true, Path: true}
	}
	return sections{Profile: true, Imports: true, Style: true, GoalSection: true, Goal: true, Gap: true, Path: true}
}

func (s *Server) stepOf(r *http.Request) int {
	path := r.URL.Path
	if r.Method != http.MethodGet {
		path = ""
		for _, raw := range []string{r.Header.Get("HX-Current-URL"), r.Referer()} {
			if u, err := url.Parse(raw); err == nil && raw != "" {
				path = u.Path
				break
			}
		}
	}
	return stepFromPath(path)
}

func (s *Server) withStep(r *http.Request, b boardView) boardView {
	b.Step = s.stepOf(r)
	b.Show = sectionsFor(b.Step)
	first := s.firstStep(b)
	for i, title := range stepTitles {
		n := i + 1
		b.Stepper = append(b.Stepper, stepLink{Number: n, Title: title, Path: stepPaths[n], Current: n == b.Step, Done: n < first})
	}
	status := s.app.AgentStatus()
	b.Agent = agentView{ClaudeCLI: status.ClaudeCLI, CodexCLI: status.CodexCLI, APIKeySet: status.APIKeySet, RulesOnly: status.RulesOnly}
	return b
}

func (s *Server) aiChosen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.aiDone
}

func (s *Server) chooseAI() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.aiDone = true
}

func (s *Server) resetLLMStatus() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.llm = s.llmStart
}

func (s *Server) testAgent(w http.ResponseWriter, r *http.Request) {
	if s.app.AgentStatus().RulesOnly {
		s.respond(w, r, noticeView{Text: "Rule-based mode is on, so no AI provider was tried. Choose Continue to use the AI again."}, nil, nil)
		return
	}
	outcome, err := s.app.TestAgent(r.Context())
	notice := noticeView{}
	if err == nil {
		s.record(outcome)
		notice.Text = "Connection test answered by " + outcome.Source + "."
		if outcome.Degraded {
			notice.Text = "No AI provider answered. learnpath will use rule-based results."
		}
	}
	s.respond(w, r, notice, nil, err)
}

func (s *Server) continueWithAI(w http.ResponseWriter, r *http.Request) {
	s.app.UseRulesOnly(false)
	s.resetLLMStatus()
	s.chooseAI()
	http.Redirect(w, r, stepPaths[stepEvidence], http.StatusSeeOther)
}

func (s *Server) continueWithoutAI(w http.ResponseWriter, r *http.Request) {
	s.app.UseRulesOnly(true)
	s.record(app.Outcome{Source: fallbackSource, Degraded: true, Warnings: []string{"rule-based mode was chosen in setup"}})
	s.chooseAI()
	http.Redirect(w, r, stepPaths[stepEvidence], http.StatusSeeOther)
}

func (s *Server) returnPath(r *http.Request) string {
	if u, err := url.Parse(r.Referer()); err == nil && stepFromPath(u.Path) != 0 {
		return u.Path
	}
	return "/"
}
