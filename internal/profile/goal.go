package profile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/diegolanda/learnpath/internal/skills"
)

type GoalKind string

const (
	GoalRole    GoalKind = "role"
	GoalProject GoalKind = "project"
	GoalStack   GoalKind = "stack"
)

func (k GoalKind) Valid() bool {
	return k == GoalRole || k == GoalProject || k == GoalStack
}

type Target struct {
	SkillID skills.ID `json:"skill_id"`
	Level   Level     `json:"level"`
}

func TargetAtDefaultLevel(id skills.ID) Target {
	return Target{SkillID: id, Level: DefaultTargetLevel}
}

type Goal struct {
	Kind    GoalKind `json:"kind"`
	Text    string   `json:"text"`
	Targets []Target `json:"targets"`
}

func NewGoal(kind GoalKind, text string, targets []Target) (Goal, error) {
	g := Goal{Kind: kind, Text: strings.TrimSpace(text), Targets: slices.Clone(targets)}
	if err := g.Validate(); err != nil {
		return Goal{}, err
	}
	return g, nil
}

func (g Goal) IsZero() bool {
	return g.Kind == "" && g.Text == "" && len(g.Targets) == 0
}

func (g Goal) Validate() error {
	if !g.Kind.Valid() {
		return fmt.Errorf("goal kind %q: %w", g.Kind, ErrUnknownGoalKind)
	}
	if strings.TrimSpace(g.Text) == "" {
		return ErrEmptyGoal
	}
	seen := make(map[skills.ID]bool, len(g.Targets))
	for _, t := range g.Targets {
		if err := t.Validate(); err != nil {
			return err
		}
		if seen[t.SkillID] {
			return fmt.Errorf("target %d: %w", t.SkillID, ErrDuplicateTarget)
		}
		seen[t.SkillID] = true
	}
	return nil
}

func (t Target) Validate() error {
	if t.SkillID <= 0 {
		return fmt.Errorf("target skill id %d: %w", t.SkillID, ErrInvalidTarget)
	}
	if t.Level < LevelAware || t.Level > LevelExpert {
		return fmt.Errorf("target %d level %d not in %d..%d: %w", t.SkillID, t.Level, LevelAware, LevelExpert, ErrLevelOutOfRange)
	}
	return nil
}

func (g Goal) clone() Goal {
	g.Targets = slices.Clone(g.Targets)
	return g
}
