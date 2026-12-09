package app

import (
	"context"

	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
)

type Agent interface {
	ResolveGoal(ctx context.Context, kind profile.GoalKind, text string) (GoalProposal, error)
	Assess(ctx context.Context, signals Signals) (Assessment, error)
	StepBrief(ctx context.Context, step path.Step, learner profile.Profile, style profile.WorkingStyle) (Brief, error)
	CheckDone(ctx context.Context, step path.Step, evidenceText string) (DoneCheck, error)
	Ping(ctx context.Context) (Outcome, error)
	UseRulesOnly(on bool)
}

type AgentStatus struct {
	ClaudeCLI bool `json:"claude_cli"`
	CodexCLI  bool `json:"codex_cli"`
	APIKeySet bool `json:"api_key_set"`
	RulesOnly bool `json:"rules_only"`
}

type Outcome struct {
	Source   string   `json:"source"`
	Degraded bool     `json:"degraded"`
	Warnings []string `json:"warnings"`
}

type ProposedTarget struct {
	profile.Target
	Reason string `json:"reason"`
}

type GoalProposal struct {
	Targets []ProposedTarget `json:"targets"`
	Outcome
}

type Signals struct {
	Items          []evidence.Item `json:"items"`
	Repos          int             `json:"repos"`
	Positions      int             `json:"positions"`
	TestFileRatio  float64         `json:"test_file_ratio"`
	CommitsPerWeek float64         `json:"commits_per_week"`
	Notes          []string        `json:"notes"`
	ResumeText     string          `json:"-"`
	Warnings       []string        `json:"warnings"`
}

type Assessment struct {
	Items []evidence.Item      `json:"items"`
	Style profile.WorkingStyle `json:"style"`
	Outcome
}

type Brief struct {
	Learn    []string `json:"learn"`
	Practice string   `json:"practice"`
	DoneWhen string   `json:"done_when"`
	Outcome
}

type DoneCheck struct {
	Done    bool     `json:"done"`
	Reason  string   `json:"reason"`
	Missing []string `json:"missing"`
	Outcome
}
