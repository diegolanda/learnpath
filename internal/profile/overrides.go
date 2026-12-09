package profile

import (
	"slices"

	"github.com/diegolanda/learnpath/internal/skills"
)

type Overrides struct {
	Added   []skills.ID `json:"added"`
	Removed []skills.ID `json:"removed"`
}

func (o Overrides) Add(id skills.ID) Overrides {
	next := o.clone()
	next.Removed = without(next.Removed, id)
	if !slices.Contains(next.Added, id) {
		next.Added = append(next.Added, id)
	}
	return next
}

func (o Overrides) Remove(id skills.ID) Overrides {
	next := o.clone()
	next.Added = without(next.Added, id)
	if !slices.Contains(next.Removed, id) {
		next.Removed = append(next.Removed, id)
	}
	return next
}

func (o Overrides) Restore(id skills.ID) Overrides {
	next := o.clone()
	next.Removed = without(next.Removed, id)
	return next
}

func (o Overrides) IsAdded(id skills.ID) bool {
	return slices.Contains(o.Added, id)
}

func (o Overrides) IsRemoved(id skills.ID) bool {
	return slices.Contains(o.Removed, id)
}

func (o Overrides) clone() Overrides {
	return Overrides{Added: slices.Clone(o.Added), Removed: slices.Clone(o.Removed)}
}

func without(ids []skills.ID, id skills.ID) []skills.ID {
	return slices.DeleteFunc(ids, func(existing skills.ID) bool { return existing == id })
}
