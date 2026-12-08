package path

import (
	"slices"

	"github.com/diegolanda/learnpath/internal/skills"
)

type Progress struct {
	Done      []Step `json:"done"`
	Remaining []Step `json:"remaining"`
	Next      Step   `json:"next"`
	HasNext   bool   `json:"has_next"`
	HoursDone int    `json:"hours_done"`
	HoursLeft int    `json:"hours_left"`
}

func Summarize(p Path, done []skills.ID) Progress {
	progress := Progress{Done: []Step{}, Remaining: []Step{}}
	for _, s := range p.Steps {
		if slices.Contains(done, s.SkillID) {
			progress.Done = append(progress.Done, s)
			progress.HoursDone += s.Hours
			continue
		}
		progress.Remaining = append(progress.Remaining, s)
		progress.HoursLeft += s.Hours
		if !progress.HasNext && unblocked(s, done) {
			progress.Next, progress.HasNext = s, true
		}
	}
	return progress
}

func unblocked(s Step, done []skills.ID) bool {
	for _, id := range s.Prerequisites {
		if !slices.Contains(done, id) {
			return false
		}
	}
	return true
}

type Diff struct {
	Kept        []skills.ID `json:"kept"`
	Added       []skills.ID `json:"added"`
	Dropped     []skills.ID `json:"dropped"`
	DoneCarried []skills.ID `json:"done_carried"`
	DoneUnused  []skills.ID `json:"done_unused"`
	HoursBefore int         `json:"hours_before"`
	HoursAfter  int         `json:"hours_after"`
}

func Compare(before, after Path, done []skills.ID) Diff {
	d := Diff{
		Kept:        []skills.ID{},
		Added:       []skills.ID{},
		Dropped:     []skills.ID{},
		DoneCarried: []skills.ID{},
		DoneUnused:  []skills.ID{},
		HoursBefore: Summarize(before, done).HoursLeft,
		HoursAfter:  Summarize(after, done).HoursLeft,
	}
	for _, s := range after.Steps {
		if before.Contains(s.SkillID) {
			d.Kept = append(d.Kept, s.SkillID)
		} else {
			d.Added = append(d.Added, s.SkillID)
		}
		if slices.Contains(done, s.SkillID) {
			d.DoneCarried = append(d.DoneCarried, s.SkillID)
		}
	}
	for _, s := range before.Steps {
		if after.Contains(s.SkillID) {
			continue
		}
		d.Dropped = append(d.Dropped, s.SkillID)
		if slices.Contains(done, s.SkillID) {
			d.DoneUnused = append(d.DoneUnused, s.SkillID)
		}
	}
	return d
}
