package skills

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

//go:embed skills.json
var catalog []byte

var (
	ErrInvalidID     = errors.New("skill id must be positive")
	ErrEmptyName     = errors.New("skill name is empty")
	ErrDuplicateID   = errors.New("duplicate skill id")
	ErrDuplicateName = errors.New("duplicate skill name")
	ErrUnknownParent = errors.New("parent skill does not exist")
	ErrCycle         = errors.New("parent links form a cycle")
	ErrTooDeep       = errors.New("skill is nested deeper than the maximum depth")
	ErrUnknownAlias  = errors.New("alias points to a skill that does not exist")
)

const MaxDepth = 2

type ID int

type Skill struct {
	ID       ID     `json:"id"`
	Name     string `json:"name"`
	ParentID ID     `json:"parent_id"`
}

func (s Skill) IsRoot() bool {
	return s.ParentID == 0
}

type Graph struct {
	byID     map[ID]Skill
	children map[ID][]Skill
	byName   map[string]ID
}

type record struct {
	ID       ID     `json:"id"`
	Name     string `json:"name"`
	ParentID *ID    `json:"parent_id"`
}

func Load() (*Graph, error) {
	g, err := Parse(catalog)
	if err != nil {
		return nil, err
	}
	if err := g.checkAliases(); err != nil {
		return nil, err
	}
	return g, nil
}

func Parse(data []byte) (*Graph, error) {
	var records []record
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("parse skills: %w", err)
	}
	list := make([]Skill, 0, len(records))
	for _, r := range records {
		list = append(list, r.toSkill())
	}
	return build(list)
}

func (r record) toSkill() Skill {
	s := Skill{ID: r.ID, Name: strings.TrimSpace(r.Name)}
	if r.ParentID != nil {
		s.ParentID = *r.ParentID
	}
	return s
}

func build(list []Skill) (*Graph, error) {
	g := &Graph{
		byID:     make(map[ID]Skill, len(list)),
		children: make(map[ID][]Skill),
		byName:   make(map[string]ID, len(list)),
	}
	for _, s := range list {
		if err := g.add(s); err != nil {
			return nil, err
		}
	}
	for _, s := range list {
		if err := g.checkParentChain(s); err != nil {
			return nil, err
		}
		if !s.IsRoot() {
			g.children[s.ParentID] = append(g.children[s.ParentID], s)
		}
	}
	for id := range g.children {
		sortByName(g.children[id])
	}
	g.indexAliases()
	return g, nil
}

func (g *Graph) add(s Skill) error {
	switch {
	case s.ID <= 0:
		return fmt.Errorf("skill %q: %w", s.Name, ErrInvalidID)
	case nameKey(s.Name) == "":
		return fmt.Errorf("skill %d: %w", s.ID, ErrEmptyName)
	}
	if _, taken := g.byID[s.ID]; taken {
		return fmt.Errorf("skill %d: %w", s.ID, ErrDuplicateID)
	}
	key := nameKey(s.Name)
	if _, taken := g.byName[key]; taken {
		return fmt.Errorf("skill %q: %w", s.Name, ErrDuplicateName)
	}
	g.byID[s.ID] = s
	g.byName[key] = s.ID
	return nil
}

func (g *Graph) checkParentChain(s Skill) error {
	seen := map[ID]bool{s.ID: true}
	for current := s; !current.IsRoot(); {
		parent, ok := g.byID[current.ParentID]
		if !ok {
			return fmt.Errorf("skill %d parent %d: %w", current.ID, current.ParentID, ErrUnknownParent)
		}
		if seen[parent.ID] {
			return fmt.Errorf("skill %d: %w", s.ID, ErrCycle)
		}
		seen[parent.ID] = true
		if len(seen) > MaxDepth+1 {
			return fmt.Errorf("skill %d: %w", s.ID, ErrTooDeep)
		}
		current = parent
	}
	return nil
}

func (g *Graph) indexAliases() {
	for _, alias := range sortedKeys(aliases) {
		g.addAlias(alias, aliases[alias])
	}
	for _, s := range g.sortedSkills() {
		if short, ok := strings.CutSuffix(strings.ToLower(s.Name), ".js"); ok {
			g.addAlias(short, s.Name)
		}
	}
}

func (g *Graph) checkAliases() error {
	for _, alias := range sortedKeys(aliases) {
		if _, ok := g.byName[nameKey(aliases[alias])]; !ok {
			return fmt.Errorf("alias %q to %q: %w", alias, aliases[alias], ErrUnknownAlias)
		}
	}
	return nil
}

func (g *Graph) sortedSkills() []Skill {
	list := make([]Skill, 0, len(g.byID))
	for _, s := range g.byID {
		list = append(list, s)
	}
	slices.SortFunc(list, func(a, b Skill) int { return int(a.ID - b.ID) })
	return list
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (g *Graph) addAlias(alias, name string) {
	id, ok := g.byName[nameKey(name)]
	if !ok {
		return
	}
	key := nameKey(alias)
	if _, taken := g.byName[key]; !taken {
		g.byName[key] = id
	}
}

func (g *Graph) ByID(id ID) (Skill, bool) {
	s, ok := g.byID[id]
	return s, ok
}

func (g *Graph) Children(id ID) []Skill {
	return append([]Skill(nil), g.children[id]...)
}

func (g *Graph) Ancestors(id ID) []Skill {
	s, ok := g.byID[id]
	if !ok {
		return nil
	}
	var chain []Skill
	for !s.IsRoot() {
		s = g.byID[s.ParentID]
		chain = append([]Skill{s}, chain...)
	}
	return chain
}

func (g *Graph) FindByName(name string) (Skill, bool) {
	id, ok := g.byName[nameKey(name)]
	if !ok {
		return Skill{}, false
	}
	return g.byID[id], true
}

func sortByName(list []Skill) {
	slices.SortFunc(list, func(a, b Skill) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
}

func nameKey(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(name)), " ")
}

func (g *Graph) All() []Skill {
	return g.sortedSkills()
}
