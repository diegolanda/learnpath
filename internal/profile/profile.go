package profile

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/diegolanda/learnpath/internal/skills"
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

type Skill struct {
	ID    skills.ID `json:"id"`
	Level Level     `json:"level"`
	Years float64   `json:"years"`
}

type Profile struct {
	ID        string              `json:"id"`
	Skills    []Skill             `json:"skills"`
	Goal      Goal                `json:"goal"`
	Overrides Overrides           `json:"overrides"`
	Done      map[skills.ID]Level `json:"done"`
	Style     WorkingStyle        `json:"style,omitzero"`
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
		return fmt.Errorf("skill %d level %d not in %d..%d: %w", s.ID, s.Level, LevelNone, LevelExpert, ErrLevelOutOfRange)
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
	for id, reached := range p.Done {
		if reached < LevelAware || reached > LevelExpert {
			return fmt.Errorf("done %d level %d not in %d..%d: %w", id, reached, LevelAware, LevelExpert, ErrLevelOutOfRange)
		}
	}
	if !p.Style.IsZero() {
		if err := p.Style.Validate(); err != nil {
			return fmt.Errorf("style: %w", err)
		}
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
	return LevelNone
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

func (p Profile) MarkDone(id skills.ID, reached Level) (Profile, error) {
	if reached < LevelAware || reached > LevelExpert {
		return Profile{}, fmt.Errorf("done %d level %d not in %d..%d: %w", id, reached, LevelAware, LevelExpert, ErrLevelOutOfRange)
	}
	next := p.clone()
	if next.Done == nil {
		next.Done = map[skills.ID]Level{}
	}
	next.Done[id] = reached
	return next, nil
}

func (p Profile) UnmarkDone(id skills.ID) Profile {
	next := p.clone()
	delete(next.Done, id)
	return next
}

func (p Profile) ReachedLevel(id skills.ID) Level {
	return p.Done[id]
}

func (p Profile) clone() Profile {
	return Profile{
		ID:        p.ID,
		Skills:    slices.Clone(p.Skills),
		Goal:      p.Goal.clone(),
		Overrides: p.Overrides.clone(),
		Done:      maps.Clone(p.Done),
		Style:     p.Style,
	}
}
