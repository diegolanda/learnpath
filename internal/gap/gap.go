package gap

import (
	"cmp"
	"slices"

	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

type Reason string

const (
	ReasonTarget       Reason = "target"
	ReasonPrerequisite Reason = "prerequisite"
	ReasonAdded        Reason = "added"
)

type Item struct {
	SkillID  skills.ID     `json:"skill_id"`
	Current  profile.Level `json:"current"`
	Required profile.Level `json:"required"`
	Reason   Reason        `json:"reason"`
}

func (i Item) LevelsToGain() int {
	return max(0, int(i.Required-i.Current))
}

func Analyze(g *skills.Graph, p profile.Profile) []Item {
	wanted := map[skills.ID]Item{}
	for _, t := range p.Goal.Targets {
		require(g, p, wanted, t.SkillID, t.Level, ReasonTarget)
	}
	for _, id := range p.Overrides.Added {
		if stillNeeded(wanted, id, p.LevelOf(id)) || p.LevelOf(id) >= profile.LevelExpert {
			continue
		}
		require(g, p, wanted, id, max(profile.DefaultTargetLevel, p.LevelOf(id)+1), ReasonAdded)
	}
	return missing(p, wanted)
}

func stillNeeded(wanted map[skills.ID]Item, id skills.ID, current profile.Level) bool {
	item, covered := wanted[id]
	return covered && item.Required > current
}

func require(g *skills.Graph, p profile.Profile, wanted map[skills.ID]Item, id skills.ID, level profile.Level, reason Reason) {
	if _, ok := g.ByID(id); !ok || p.Overrides.IsRemoved(id) {
		return
	}
	raise(wanted, Item{SkillID: id, Required: level, Reason: reason})
	for _, ancestor := range g.Ancestors(id) {
		if p.Overrides.IsRemoved(ancestor.ID) {
			continue
		}
		raise(wanted, Item{SkillID: ancestor.ID, Required: profile.PrerequisiteLevel, Reason: ReasonPrerequisite})
	}
}

func raise(wanted map[skills.ID]Item, next Item) {
	current, seen := wanted[next.SkillID]
	if !seen {
		wanted[next.SkillID] = next
		return
	}
	current.Required = max(current.Required, next.Required)
	if next.Reason != ReasonPrerequisite {
		current.Reason = next.Reason
	}
	wanted[next.SkillID] = current
}

func missing(p profile.Profile, wanted map[skills.ID]Item) []Item {
	items := make([]Item, 0, len(wanted))
	for _, item := range wanted {
		item.Current = p.LevelOf(item.SkillID)
		if item.Current >= item.Required {
			continue
		}
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b Item) int { return cmp.Compare(a.SkillID, b.SkillID) })
	return items
}

func Priority(p profile.Profile) []skills.ID {
	order := make([]skills.ID, 0, len(p.Goal.Targets)+len(p.Overrides.Added))
	for _, t := range p.Goal.Targets {
		if !p.Overrides.IsRemoved(t.SkillID) {
			order = append(order, t.SkillID)
		}
	}
	return append(order, p.Overrides.Added...)
}
