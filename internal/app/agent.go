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
	StepBrief(ctx context.Context, step path.Step, learner profile.Profile, style WorkingStyle) (Brief, error)
	CheckDone(ctx context.Context, step path.Step, evidenceText string) (DoneCheck, error)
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
	TestFileRatio  float64         `json:"test_file_ratio"`
	CommitsPerWeek float64         `json:"commits_per_week"`
	Notes          []string        `json:"notes"`
}

type LearningMode string

const (
	LearnByBuilding LearningMode = "build"
	LearnByReading  LearningMode = "read"
	LearnByExample  LearningMode = "example"
)

func (m LearningMode) Valid() bool {
	return m == LearnByBuilding || m == LearnByReading || m == LearnByExample
}

type WorkingStyle struct {
	LearnsBy   LearningMode `json:"learns_by"`
	TestsFirst bool         `json:"tests_first"`
	SmallSteps bool         `json:"small_steps"`
	Summary    string       `json:"summary"`
}

type Assessment struct {
	Items []evidence.Item `json:"items"`
	Style WorkingStyle    `json:"style"`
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
