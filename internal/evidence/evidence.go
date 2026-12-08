package evidence

import (
	"cmp"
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
	Source  Source
	SkillID skills.ID
	Level   profile.Level
	Years   float64
	Note    string
}

type Suggestion struct {
	SkillID  skills.ID
	Level    profile.Level
	Years    float64
	Sources  []Source
	Evidence []Item
}

func (s Suggestion) AsSkill() profile.Skill {
	return profile.Skill{ID: s.SkillID, Level: s.Level, Years: s.Years}
}

type Skipped struct {
	Item   Item
	Reason error
}

type Proposal struct {
	Suggestions []Suggestion
	Skipped     []Skipped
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
	return s
}

func strongestFirst(a, b Item) int {
	return cmp.Or(
		cmp.Compare(b.Level, a.Level),
		cmp.Compare(b.Years, a.Years),
		cmp.Compare(a.Source, b.Source),
		cmp.Compare(a.Note, b.Note),
	)
}
