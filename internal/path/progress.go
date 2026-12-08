package path

import (
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

type Done map[skills.ID]profile.Level

func (d Done) Covers(s Step) bool {
	reached, ok := d[s.SkillID]
	return ok && reached >= s.Required
}

func (d Done) PartlyCovers(s Step) bool {
	reached, ok := d[s.SkillID]
	return ok && reached > s.Current && reached < s.Required
}

type Progress struct {
	Done      []Step `json:"done"`
	Remaining []Step `json:"remaining"`
	Next      Step   `json:"next"`
	HasNext   bool   `json:"has_next"`
	HoursDone int    `json:"hours_done"`
	HoursLeft int    `json:"hours_left"`
}

func Summarize(p Path, done Done) Progress {
	progress := Progress{Done: []Step{}, Remaining: []Step{}}
	finished := map[skills.ID]bool{}
	for _, s := range p.Steps {
		if done.Covers(s) {
			progress.Done = append(progress.Done, s)
			finished[s.SkillID] = true
			continue
		}
		left := s.From(done[s.SkillID])
		progress.Remaining = append(progress.Remaining, left)
		progress.HoursLeft += left.Hours
		if !progress.HasNext && unblocked(s, finished) {
			progress.Next, progress.HasNext = left, true
		}
	}
	progress.HoursDone = p.Hours() - progress.HoursLeft
	return progress
}

func unblocked(s Step, finished map[skills.ID]bool) bool {
	for _, id := range s.Prerequisites {
		if !finished[id] {
			return false
		}
	}
	return true
}

type Diff struct {
	Kept          []skills.ID `json:"kept"`
	Added         []skills.ID `json:"added"`
	Dropped       []skills.ID `json:"dropped"`
	DoneCarried   []skills.ID `json:"done_carried"`
	PartlyCarried []skills.ID `json:"partly_carried"`
	DoneUnused    []skills.ID `json:"done_unused"`
	HoursBefore   int         `json:"hours_before"`
	HoursAfter    int         `json:"hours_after"`
}

func Compare(before, after Path, done Done) Diff {
	d := Diff{
		Kept:          []skills.ID{},
		Added:         []skills.ID{},
		Dropped:       []skills.ID{},
		DoneCarried:   []skills.ID{},
		PartlyCarried: []skills.ID{},
		DoneUnused:    []skills.ID{},
		HoursBefore:   Summarize(before, done).HoursLeft,
		HoursAfter:    Summarize(after, done).HoursLeft,
	}
	for _, s := range after.Steps {
		if before.Contains(s.SkillID) {
			d.Kept = append(d.Kept, s.SkillID)
		} else {
			d.Added = append(d.Added, s.SkillID)
		}
		switch {
		case done.Covers(s):
			d.DoneCarried = append(d.DoneCarried, s.SkillID)
		case done.PartlyCovers(s):
			d.PartlyCarried = append(d.PartlyCarried, s.SkillID)
		}
	}
	for _, s := range before.Steps {
		if after.Contains(s.SkillID) {
			continue
		}
		d.Dropped = append(d.Dropped, s.SkillID)
		if done.Covers(s) {
			d.DoneUnused = append(d.DoneUnused, s.SkillID)
		}
	}
	return d
}
