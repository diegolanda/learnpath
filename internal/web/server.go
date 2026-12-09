package web

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

//go:embed templates/*.html
var templateFiles embed.FS

//go:embed static
var staticFiles embed.FS

const fallbackSource = "fallback"

type UseCases interface {
	Profile(ctx context.Context, id string) (profile.Profile, error)
	SetSkill(ctx context.Context, id string, skill profile.Skill) (profile.Profile, error)
	AddSkill(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error)
	RemoveSkill(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error)
	RestoreSkill(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error)
	Gap(ctx context.Context, id string) ([]gap.Item, error)
	Path(ctx context.Context, id string) (app.Plan, error)
	SetGoal(ctx context.Context, id string, kind profile.GoalKind, text string) (app.GoalSet, error)
	PreviewGoalChange(ctx context.Context, id string, kind profile.GoalKind, text string) (app.GoalChange, error)
	ApplyGoalChange(ctx context.Context, id string, goal profile.Goal) (profile.Profile, error)
	MarkDone(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error)
	UnmarkDone(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error)
	StepBrief(ctx context.Context, id string, skillID skills.ID) (app.Brief, error)
	CheckDone(ctx context.Context, id string, skillID skills.ID, evidenceText string) (app.DoneCheck, error)
	ImportGitHub(ctx context.Context, username string) (app.Import, error)
	AcceptImport(ctx context.Context, id string, accepted app.Accepted) (profile.Profile, error)
	ImportLinkedIn(ctx context.Context, archive io.ReaderAt, size int64) (app.Import, error)
	ImportResume(ctx context.Context, text string) (app.Import, error)
	AgentStatus() app.AgentStatus
	TestAgent(ctx context.Context) (app.Outcome, error)
	UseRulesOnly(on bool)
}

type Config struct {
	App          UseCases
	Graph        *skills.Graph
	ProfileID    string
	ProfileLabel string
	Providers    []string
	GitHubUser   string
	GitHubVia    string
	DemoLinkedIn []byte
	DemoResume   string
	Logger       *slog.Logger
}

type Server struct {
	app          UseCases
	graph        *skills.Graph
	profileID    string
	profileLabel string
	githubUser   string
	githubVia    string
	demoLinkedIn []byte
	demoResume   string
	log          *slog.Logger
	pages        *template.Template
	mux          *http.ServeMux

	mu          sync.Mutex
	llm         llmStatus
	llmStart    llmStatus
	proposal    *app.GoalProposal
	pending     *app.GoalProposal
	pendingGoal string
	imported    *app.Import
	importSeq   uint64
	aiDone      bool
}

type llmStatus struct {
	Source   string
	Degraded bool
	Used     bool
	Warnings []string
}

func New(cfg Config) (*Server, error) {
	pages, err := template.New("pages").Funcs(templateFuncs).ParseFS(templateFiles, "templates/*.html")
	if err != nil {
		return nil, err
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &Server{
		app:          cfg.App,
		graph:        cfg.Graph,
		profileID:    cfg.ProfileID,
		profileLabel: cfg.ProfileLabel,
		githubUser:   cfg.GitHubUser,
		githubVia:    cfg.GitHubVia,
		demoLinkedIn: cfg.DemoLinkedIn,
		demoResume:   cfg.DemoResume,
		log:          logger,
		pages:        pages,
		mux:          http.NewServeMux(),
		llm:          initialStatus(cfg.Providers),
		llmStart:     initialStatus(cfg.Providers),
	}
	s.routes()
	return s, nil
}

func initialStatus(providers []string) llmStatus {
	if len(providers) == 0 {
		return llmStatus{Source: fallbackSource, Degraded: true, Warnings: []string{"no LLM provider is configured"}}
	}
	return llmStatus{Source: providers[0]}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := fromThisApp(r); err != nil {
		s.logFailure(r, err, http.StatusForbidden)
		http.Error(w, "This server only accepts requests from its own page on this computer.", http.StatusForbidden)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func fromThisApp(r *http.Request) error {
	if !isLoopback(r.Host) {
		return fmt.Errorf("host %q: %w", r.Host, errNotLocal)
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return nil
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return fmt.Errorf("fetch site %q: %w", r.Header.Get("Sec-Fetch-Site"), errCrossSite)
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			return fmt.Errorf("origin %q: %w", origin, errCrossSite)
		}
	}
	return nil
}

func isLoopback(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) routes() {
	static, _ := fs.Sub(staticFiles, "static")
	s.mux.Handle("GET /static/", noListing(http.StripPrefix("/static/", http.FileServerFS(static))))
	s.mux.HandleFunc("GET /{$}", s.home)
	s.mux.HandleFunc("GET /setup/ai", s.page)
	s.mux.HandleFunc("GET /setup/evidence", s.page)
	s.mux.HandleFunc("GET /setup/goal", s.page)
	s.mux.HandleFunc("GET /dashboard", s.page)
	s.mux.HandleFunc("POST /setup/ai/test", s.testAgent)
	s.mux.HandleFunc("POST /setup/ai/continue", s.continueWithAI)
	s.mux.HandleFunc("POST /setup/ai/rules", s.continueWithoutAI)
	s.mux.HandleFunc("POST /skills", s.setSkillForm)
	s.mux.HandleFunc("POST /goal", s.resolveGoalForm)
	s.mux.HandleFunc("POST /goal/apply", s.applyGoalForm)
	s.mux.HandleFunc("GET /goal/keep", s.keepGoal)
	s.mux.HandleFunc("POST /gap/add", s.addSkillForm)
	s.mux.HandleFunc("POST /gap/remove/{skill}", s.removeSkillForm)
	s.mux.HandleFunc("POST /gap/restore/{skill}", s.restoreSkillForm)
	s.mux.HandleFunc("POST /steps/{skill}/done", s.markDoneForm)
	s.mux.HandleFunc("POST /steps/{skill}/undo", s.unmarkDoneForm)
	s.mux.HandleFunc("GET /steps/{skill}/brief", s.briefFragment)
	s.mux.HandleFunc("POST /steps/{skill}/check", s.checkForm)
	s.mux.HandleFunc("POST /import/github", s.importGitHubForm)
	s.mux.HandleFunc("POST /import/accept", s.acceptImportForm)
	s.mux.HandleFunc("POST /import/cancel", s.cancelImport)
	s.mux.HandleFunc("POST /import/linkedin", s.importLinkedInForm)
	s.mux.HandleFunc("POST /import/linkedin/demo", s.importDemoLinkedIn)
	s.mux.HandleFunc("POST /import/resume", s.importResumeForm)
	s.mux.HandleFunc("POST /import/resume/demo", s.importDemoResume)
	s.apiRoutes()
}

func noListing(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) record(o app.Outcome) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.llm = llmStatus{Source: o.Source, Degraded: o.Degraded, Used: true, Warnings: slices.Clone(o.Warnings)}
}

func (s *Server) remember(p app.GoalProposal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.proposal = &p
}

func (s *Server) status() (llmStatus, *app.GoalProposal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.llm, s.proposal
}
