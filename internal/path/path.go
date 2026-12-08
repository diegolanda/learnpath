package path

import (
	"cmp"
	"slices"

	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

var hoursPerLevelByDepth = []int{20, 12, 8}

func hoursPerLevel(depth int) int {
	return hoursPerLevelByDepth[min(depth, len(hoursPerLevelByDepth)-1)]
}

type Step struct {
	gap.Item
	Hours         int         `json:"hours"`
	HoursPerLevel int         `json:"hours_per_level"`
	Prerequisites []skills.ID `json:"prerequisites"`
}

type Path struct {
	Steps []Step `json:"steps"`
}

func (p Path) Hours() int {
	total := 0
	for _, s := range p.Steps {
		total += s.Hours
	}
	return total
}

func (s Step) From(reached profile.Level) Step {
	if reached <= s.Current {
		return s
	}
	s.Current = min(reached, s.Required)
	s.Hours = s.LevelsToGain() * s.HoursPerLevel
	return s
}

func (p Path) Contains(id skills.ID) bool {
	_, ok := p.step(id)
	return ok
}

func (p Path) step(id skills.ID) (Step, bool) {
	for _, s := range p.Steps {
		if s.SkillID == id {
			return s, true
		}
	}
	return Step{}, false
}

func Build(g *skills.Graph, items []gap.Item, priority []skills.ID) Path {
	b := builder{graph: g, steps: []Step{}, pending: make(map[skills.ID]gap.Item, len(items))}
	for _, item := range items {
		b.pending[item.SkillID] = item
	}
	for _, id := range priority {
		b.walk(id)
	}
	for _, id := range b.leftovers() {
		b.walk(id)
	}
	return Path{Steps: b.steps}
}

type builder struct {
	graph   *skills.Graph
	pending map[skills.ID]gap.Item
	steps   []Step
}

func (b *builder) walk(id skills.ID) {
	for _, ancestor := range b.graph.Ancestors(id) {
		b.emit(ancestor.ID)
	}
	b.emit(id)
}

func (b *builder) emit(id skills.ID) {
	item, ok := b.pending[id]
	if !ok {
		return
	}
	delete(b.pending, id)
	ancestors := b.graph.Ancestors(id)
	step := Step{Item: item, HoursPerLevel: hoursPerLevel(len(ancestors)), Prerequisites: []skills.ID{}}
	step.Hours = step.LevelsToGain() * step.HoursPerLevel
	for _, ancestor := range ancestors {
		if b.listed(ancestor.ID) {
			step.Prerequisites = append(step.Prerequisites, ancestor.ID)
		}
	}
	b.steps = append(b.steps, step)
}

func (b *builder) listed(id skills.ID) bool {
	return slices.ContainsFunc(b.steps, func(s Step) bool { return s.SkillID == id })
}

func (b *builder) leftovers() []skills.ID {
	ids := make([]skills.ID, 0, len(b.pending))
	for id := range b.pending {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, cmp.Compare[skills.ID])
	return ids
}
