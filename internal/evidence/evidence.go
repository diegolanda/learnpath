package evidence

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

type Source string

const (
	SourceLinkedIn Source = "linkedin"
	SourceResume   Source = "resume"
	SourceGitHub   Source = "github"
	SourceAgent    Source = "agent"
)

var (
	ErrUnknownSkill  = errors.New("skill is not in the catalog")
	ErrUnknownSource = errors.New("evidence source is not known")
)

func (s Source) Valid() bool {
	return s == SourceLinkedIn || s == SourceResume || s == SourceGitHub || s == SourceAgent
}

type Item struct {
	Source  Source        `json:"source"`
	SkillID skills.ID     `json:"skill_id"`
	Level   profile.Level `json:"level"`
	Years   float64       `json:"years"`
	Note    string        `json:"note"`
}

const (
	LevelConflictSpread profile.Level = 2
	YearsConflictSpread float64       = 2
	YearsConflictRatio  float64       = 2
	YearsMinimumSpread  float64       = 1
)

type ConflictField string

const (
	ConflictLevel ConflictField = "level"
	ConflictYears ConflictField = "years"
)

type Conflict struct {
	Field  ConflictField `json:"field"`
	Claims []Item        `json:"claims"`
}

func (c Conflict) Lowest() Item {
	return c.Claims[0]
}

func (c Conflict) Highest() Item {
	return c.Claims[len(c.Claims)-1]
}

type Suggestion struct {
	SkillID   skills.ID     `json:"skill_id"`
	Level     profile.Level `json:"level"`
	Years     float64       `json:"years"`
	Sources   []Source      `json:"sources"`
	Evidence  []Item        `json:"evidence"`
	Conflicts []Conflict    `json:"conflicts"`
}

func (s Suggestion) NeedsAnswer() bool {
	return len(s.Conflicts) > 0
}

func (s Suggestion) AsSkill() profile.Skill {
	return profile.Skill{ID: s.SkillID, Level: s.Level, Years: s.Years}
}

type Skipped struct {
	Item   Item  `json:"item"`
	Reason error `json:"-"`
}

func (s Skipped) MarshalJSON() ([]byte, error) {
	reason := ""
	if s.Reason != nil {
		reason = s.Reason.Error()
	}
	return json.Marshal(struct {
		Item   Item   `json:"item"`
		Reason string `json:"reason"`
	}{s.Item, reason})
}

type Proposal struct {
	Suggestions []Suggestion `json:"suggestions"`
	Skipped     []Skipped    `json:"skipped"`
}

func (p Proposal) For(id skills.ID) (Suggestion, bool) {
	i := slices.IndexFunc(p.Suggestions, func(s Suggestion) bool { return s.SkillID == id })
	if i < 0 {
		return Suggestion{}, false
	}
	return p.Suggestions[i], true
}

func Merge(graph *skills.Graph, items []Item) Proposal {
	var proposal Proposal
	bySkill := make(map[skills.ID][]Item)
	for _, item := range items {
		if err := check(graph, item); err != nil {
			proposal.Skipped = append(proposal.Skipped, Skipped{Item: item, Reason: err})
			continue
		}
		bySkill[item.SkillID] = append(bySkill[item.SkillID], item)
	}
	for id, group := range bySkill {
		proposal.Suggestions = append(proposal.Suggestions, suggest(id, group))
	}
	slices.SortFunc(proposal.Suggestions, func(a, b Suggestion) int { return cmp.Compare(a.SkillID, b.SkillID) })
	return proposal
}

func check(graph *skills.Graph, item Item) error {
	if !item.Source.Valid() {
		return fmt.Errorf("skill %d from %q: %w", item.SkillID, item.Source, ErrUnknownSource)
	}
	if _, ok := graph.ByID(item.SkillID); !ok {
		return fmt.Errorf("skill %d from %s: %w", item.SkillID, item.Source, ErrUnknownSkill)
	}
	if err := (profile.Skill{ID: item.SkillID, Level: item.Level, Years: item.Years}).Validate(); err != nil {
		return fmt.Errorf("from %s: %w", item.Source, err)
	}
	return nil
}

func suggest(id skills.ID, group []Item) Suggestion {
	slices.SortFunc(group, strongestFirst)
	s := Suggestion{SkillID: id, Level: group[0].Level, Evidence: group}
	for _, item := range group {
		s.Years = max(s.Years, item.Years)
		if !slices.Contains(s.Sources, item.Source) {
			s.Sources = append(s.Sources, item.Source)
		}
	}
	slices.Sort(s.Sources)
	s.Conflicts = conflicts(group)
	return s
}

func conflicts(group []Item) []Conflict {
	var found []Conflict
	byLevel := ascending(group, func(i Item) float64 { return float64(i.Level) })
	if levelsConflict(byLevel) {
		found = append(found, Conflict{Field: ConflictLevel, Claims: byLevel})
	}
	known := slices.DeleteFunc(slices.Clone(group), func(i Item) bool { return i.Years == 0 })
	byYears := ascending(known, func(i Item) float64 { return i.Years })
	if yearsConflict(byYears) {
		found = append(found, Conflict{Field: ConflictYears, Claims: byYears})
	}
	return found
}

func levelsConflict(byLevel []Item) bool {
	return len(byLevel) > 1 && byLevel[len(byLevel)-1].Level-byLevel[0].Level >= LevelConflictSpread
}

func yearsConflict(byYears []Item) bool {
	if len(byYears) < 2 {
		return false
	}
	low, high := byYears[0].Years, byYears[len(byYears)-1].Years
	spread := high - low
	return spread > YearsConflictSpread || (spread >= YearsMinimumSpread && high >= YearsConflictRatio*low)
}

func ascending(group []Item, value func(Item) float64) []Item {
	sorted := slices.Clone(group)
	slices.SortFunc(sorted, func(a, b Item) int {
		return cmp.Or(cmp.Compare(value(a), value(b)), strongestFirst(a, b))
	})
	return sorted
}

func strongestFirst(a, b Item) int {
	return cmp.Or(
		cmp.Compare(b.Level, a.Level),
		cmp.Compare(b.Years, a.Years),
		cmp.Compare(a.Source, b.Source),
		cmp.Compare(a.Note, b.Note),
	)
}
