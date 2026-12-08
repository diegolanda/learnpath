package profile

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/diegolanda/learnpath/internal/skills"
)

const (
	MinLevel           Level = 0
	MaxLevel           Level = 5
	DefaultTargetLevel Level = 3
	PrerequisiteLevel  Level = 2
)

var (
	ErrLevelOutOfRange = errors.New("level out of range")
	ErrInvalidYears    = errors.New("years must be a finite number, zero or more")
	ErrDuplicateSkill  = errors.New("profile lists the same skill twice")
	ErrUnknownGoalKind = errors.New("goal kind must be role, project or stack")
	ErrEmptyGoal       = errors.New("goal text is empty")
	ErrDuplicateTarget = errors.New("goal lists the same skill twice")
	ErrInvalidTarget   = errors.New("goal target has no valid skill id")
)

type Level int

func (l Level) Valid() bool {
	return l >= MinLevel && l <= MaxLevel
}

type Skill struct {
	ID    skills.ID `json:"id"`
	Level Level     `json:"level"`
	Years float64   `json:"years"`
}

type Profile struct {
	ID        string      `json:"id"`
	Skills    []Skill     `json:"skills"`
	Goal      Goal        `json:"goal"`
	Overrides Overrides   `json:"overrides"`
	Done      []skills.ID `json:"done"`
}

func New(id string) Profile {
	return Profile{ID: id}
}

func (p Profile) WithSkill(s Skill) (Profile, error) {
	if err := s.Validate(); err != nil {
		return Profile{}, err
	}
	next := p.clone()
	next.Skills = slices.DeleteFunc(next.Skills, func(existing Skill) bool { return existing.ID == s.ID })
	next.Skills = append(next.Skills, s)
	slices.SortFunc(next.Skills, func(a, b Skill) int { return cmp.Compare(a.ID, b.ID) })
	return next, nil
}

func (s Skill) Validate() error {
	if !s.Level.Valid() {
		return fmt.Errorf("skill %d level %d not in %d..%d: %w", s.ID, s.Level, MinLevel, MaxLevel, ErrLevelOutOfRange)
	}
	if s.Years < 0 || math.IsNaN(s.Years) || math.IsInf(s.Years, 0) {
		return fmt.Errorf("skill %d years %v: %w", s.ID, s.Years, ErrInvalidYears)
	}
	return nil
}

func (p Profile) Validate() error {
	seen := make(map[skills.ID]bool, len(p.Skills))
	for _, s := range p.Skills {
		if err := s.Validate(); err != nil {
			return err
		}
		if seen[s.ID] {
			return fmt.Errorf("skill %d: %w", s.ID, ErrDuplicateSkill)
		}
		seen[s.ID] = true
	}
	if p.Goal.IsZero() {
		return nil
	}
	return p.Goal.Validate()
}

func (p Profile) WithoutSkill(id skills.ID) Profile {
	next := p.clone()
	next.Skills = slices.DeleteFunc(next.Skills, func(existing Skill) bool { return existing.ID == id })
	return next
}

func (p Profile) LevelOf(id skills.ID) Level {
	for _, s := range p.Skills {
		if s.ID == id {
			return s.Level
		}
	}
	return MinLevel
}

func (p Profile) WithGoal(g Goal) (Profile, error) {
	if err := g.Validate(); err != nil {
		return Profile{}, err
	}
	next := p.clone()
	next.Goal = g.clone()
	return next, nil
}

func (p Profile) WithOverrides(o Overrides) Profile {
	next := p.clone()
	next.Overrides = o.clone()
	return next
}

func (p Profile) MarkDone(id skills.ID) Profile {
	if p.IsDone(id) {
		return p.clone()
	}
	next := p.clone()
	next.Done = append(next.Done, id)
	return next
}

func (p Profile) UnmarkDone(id skills.ID) Profile {
	next := p.clone()
	next.Done = slices.DeleteFunc(next.Done, func(existing skills.ID) bool { return existing == id })
	return next
}

func (p Profile) IsDone(id skills.ID) bool {
	return slices.Contains(p.Done, id)
}

func (p Profile) clone() Profile {
	return Profile{
		ID:        p.ID,
		Skills:    slices.Clone(p.Skills),
		Goal:      p.Goal.clone(),
		Overrides: p.Overrides.clone(),
		Done:      slices.Clone(p.Done),
	}
}
