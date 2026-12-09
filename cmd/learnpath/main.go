package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/diegolanda/learnpath/internal/agent"
	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/ingest/github"
	"github.com/diegolanda/learnpath/internal/ingest/linkedin"
	"github.com/diegolanda/learnpath/internal/ingest/resume"
	"github.com/diegolanda/learnpath/internal/skills"
	"github.com/diegolanda/learnpath/internal/store"
	"github.com/diegolanda/learnpath/internal/web"
)

const (
	learnerProfileID = "me"
	shutdownGrace    = 10 * time.Second
)

var errUsage = errors.New("invalid command line")

type options struct {
	addr string
	data string
	llm  agent.Mode
	demo bool

	githubPrivate bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ctx.Done()
		stop()
	}()
	err := run(ctx, os.Args[1:], os.Getenv, os.Stderr, nil)
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return
	case errors.Is(err, errUsage):
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "learnpath:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer, ready func(addr string)) error {
	opts, err := parseOptions(args, stderr)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	handler, err := build(ctx, opts, getenv, logger)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", opts.addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", opts.addr, err)
	}
	requests, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()
	server := &http.Server{
		Handler:           handler,
		BaseContext:       func(net.Listener) context.Context { return requests },
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      agent.DefaultBudget + github.ImportBudget + 25*time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
	logger.Info("learnpath is running", "url", "http://"+listener.Addr().String(), "demo", opts.demo, "data", opts.data)
	if ready != nil {
		ready(listener.Addr().String())
	}
	server.RegisterOnShutdown(cancelRequests)
	return serve(ctx, server, listener, logger)
}

func parseOptions(args []string, stderr io.Writer) (options, error) {
	fs := flag.NewFlagSet("learnpath", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var opts options
	var llm string
	fs.StringVar(&opts.addr, "addr", "127.0.0.1:8080", "address to listen on")
	fs.StringVar(&opts.data, "data", "data/profiles.json", "JSON file that stores profiles")
	fs.StringVar(&llm, "llm", string(agent.ModeAuto), "LLM providers: off, auto, claude, codex or api")
	fs.BoolVar(&opts.demo, "demo", false, "start with an invented demo profile, reset on every start")
	fs.BoolVar(&opts.githubPrivate, "github-private", false, "also read private GitHub repos (needs gh signed in as that user); they can hold client code")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{}, err
		}
		return options{}, fmt.Errorf("%w: %w", errUsage, err)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q; flags start with --\n", fs.Arg(0))
		return options{}, fmt.Errorf("%w: unexpected argument %q", errUsage, fs.Arg(0))
	}
	mode, err := agent.ParseMode(llm)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return options{}, fmt.Errorf("%w: %w", errUsage, err)
	}
	opts.llm = mode
	return opts, nil
}

func build(ctx context.Context, opts options, getenv func(string) string, logger *slog.Logger) (http.Handler, error) {
	graph, err := skills.Load()
	if err != nil {
		return nil, fmt.Errorf("load skill catalog: %w", err)
	}
	profiles := store.NewJSONStore(opts.data)
	profileID, label := learnerProfileID, ""
	if opts.demo {
		if err := seedDemo(ctx, graph, profiles); err != nil {
			return nil, err
		}
		profileID, label = demoProfileID, demoLabel
	}
	setup := agent.SetupFromEnv(opts.llm, getenv)
	providers := agent.Providers(setup)
	names := make([]string, 0, len(providers))
	for _, p := range providers {
		names = append(names, p.Name())
	}
	logger.Info("LLM providers", "mode", opts.llm, "providers", names, "forced_failure", setup.ForceFail)
	learner := agent.New(graph, agent.Config{Providers: providers, Logger: logger})
	source, err := githubSource(ctx, opts, graph, logger)
	if err != nil {
		return nil, err
	}
	var demoExport []byte
	var demoResume string
	if opts.demo {
		if demoExport, err = linkedin.DemoExport(); err != nil {
			return nil, err
		}
		demoResume = resume.DemoText
	}
	sources := app.Sources{GitHub: source.importer, LinkedIn: linkedin.NewReader(graph, time.Now), Resume: resume.NewReader(graph)}
	return web.New(web.Config{
		App:          app.NewService(graph, profiles, learner, sources).WithAgentStatus(agentStatus(getenv)),
		DemoLinkedIn: demoExport,
		DemoResume:   demoResume,
		Graph:        graph,
		ProfileID:    profileID,
		ProfileLabel: label,
		Providers:    names,
		GitHubUser:   source.user,
		GitHubVia:    source.via,
		Logger:       logger,
	})
}

type githubSetup struct {
	importer *github.Importer
	user     string
	via      string
}

func githubSource(ctx context.Context, opts options, graph *skills.Graph, logger *slog.Logger) (githubSetup, error) {
	var client github.Client
	setup := githubSetup{}
	if opts.demo {
		demo, err := github.NewDemoClient()
		if err != nil {
			return githubSetup{}, err
		}
		client, setup.user = demo, github.DemoUsername
	} else {
		client = github.Choose(ctx, github.GHClient{})
	}
	importer, err := github.NewImporter(client, graph, github.Options{Private: opts.githubPrivate})
	if err != nil {
		return githubSetup{}, fmt.Errorf("set up GitHub import: %w", err)
	}
	setup.importer, setup.via = importer, client.Name()
	logger.Info("GitHub import", "via", setup.via, "private_repos", opts.githubPrivate)
	return setup, nil
}

func serve(ctx context.Context, server *http.Server, listener net.Listener, logger *slog.Logger) error {
	failed := make(chan error, 1)
	go func() {
		failed <- server.Serve(listener)
	}()
	select {
	case err := <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	logger.Info("shutting down", "grace", shutdownGrace)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Warn("requests still running after the grace period, closing them", "err", err)
		if closeErr := server.Close(); closeErr != nil {
			return fmt.Errorf("close server: %w", closeErr)
		}
	}
	if err := <-failed; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func agentStatus(getenv func(string) string) app.AgentStatus {
	return app.AgentStatus{
		ClaudeCLI: onPath("claude"),
		CodexCLI:  onPath("codex"),
		APIKeySet: getenv("ANTHROPIC_API_KEY") != "",
	}
}

func onPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
