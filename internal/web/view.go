package web

import (
	"context"
	"fmt"
	"html/template"
	"slices"
	"strings"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

var templateFuncs = template.FuncMap{
	"dots": func(level int) []bool {
		out := make([]bool, int(profile.LevelExpert))
		for i := range out {
			out[i] = i < level
		}
		return out
	},
	"join": func(items []string) string { return strings.Join(items, ", ") },
}

type pageView struct {
	Label  string
	Status statusView
	Notice noticeView
	Board  boardView
}

type statusView struct {
	Label    string
	Degraded bool
	Banner   string
	OOB      bool
}

type noticeView struct {
	Error bool
	Text  string
}

type levelOption struct {
	Value int
	Label string
}

type skillRow struct {
	ID    skills.ID
	Name  string
	Level int
	Years float64
}

type kindOption struct {
	Value   profile.GoalKind
	Label   string
	Checked bool
}

type targetView struct {
	Name   string
	Level  profile.Level
	Reason string
}

type goalView struct {
	Text     string
	Kinds    []kindOption
	Has      bool
	Targets  []targetView
	Source   string
	Degraded bool
	Warnings []string
}

type chipView struct {
	ID    skills.ID
	Name  string
	Range string
	Added bool
}

type progressView struct {
	DoneCount int
	Total     int
	Percent   int
	HoursLeft int
	Next      string
	HasNext   bool
}

type stepView struct {
	ID        skills.ID
	Order     int
	Name      string
	Range     string
	Hours     int
	Why       string
	Done      bool
	Ready     bool
	BlockedBy string
}

type boardView struct {
	Step         int
	Stepper      []stepLink
	Agent        agentView
	Show         sections
	Notice       noticeView
	MaxLevel     int
	DefaultLevel int
	Skills       []skillRow
	Levels       []levelOption
	Catalog      []string
	Goal         goalView
	Gap          []chipView
	Removed      []chipView
	Known        []string
	Progress     progressView
	Steps        []stepView
	Change       *changeView
	Import       importView
	Style        *styleView
}

type hiddenTarget struct {
	ID    skills.ID
	Level profile.Level
}

type changeView struct {
	Text        string
	Kind        profile.GoalKind
	Targets     []hiddenTarget
	Carried     []string
	Kept        []string
	Added       []string
	Dropped     []string
	Unused      []string
	HoursBefore int
	HoursAfter  int
	Source      string
	Degraded    bool
	Warnings    []string
}

type briefView struct {
	ID       skills.ID
	Name     string
	Learn    []string
	Practice string
	DoneWhen string
	Source   string
	Degraded bool
	Error    string
	Verdict  *verdictView
}

type verdictView struct {
	ID       skills.ID
	Done     bool
	Reason   string
	Missing  []string
	Source   string
	Degraded bool
	Error    string
}

var kindLabels = []kindOption{
	{Value: profile.GoalRole, Label: "Role"},
	{Value: profile.GoalProject, Label: "Project"},
	{Value: profile.GoalStack, Label: "New stack"},
}

func (s *Server) statusView(oob bool) statusView {
	llm, _ := s.status()
	v := statusView{Degraded: llm.Degraded, OOB: oob}
	switch {
	case llm.Degraded:
		v.Label = "LLM: fallback · rule-based"
		v.Banner = "The LLM is unavailable. Showing rule-based results: goals and resumes matched by skill names, generic briefs, and done checks you confirm yourself."
		if len(llm.Warnings) > 0 {
			v.Banner += " Details: " + strings.Join(llm.Warnings, "; ") + "."
		}
	case llm.Used:
		v.Label = "LLM: " + llm.Source
	default:
		v.Label = "LLM: " + llm.Source + " · not used yet"
	}
	return v
}

func (s *Server) board(ctx context.Context) (boardView, error) {
	p, err := s.app.Profile(ctx, s.profileID)
	if err != nil {
		return boardView{}, err
	}
	items, err := s.app.Gap(ctx, s.profileID)
	if err != nil {
		return boardView{}, err
	}
	plan, err := s.app.Path(ctx, s.profileID)
	if err != nil {
		return boardView{}, err
	}
	_, proposal := s.status()
	return boardView{
		MaxLevel:     int(profile.LevelExpert),
		DefaultLevel: int(profile.DefaultTargetLevel),
		Skills:       s.skillRows(p),
		Levels:       levelOptions(),
		Catalog:      s.catalogNames(),
		Goal:         s.goalView(p, proposal),
		Gap:          s.chips(items, p),
		Removed:      s.removedChips(p),
		Known:        s.known(p),
		Progress:     s.progress(plan),
		Steps:        s.steps(plan, p),
		Import:       s.importView(p),
		Style:        styleOf(p.Style),
	}, nil
}

func levelOptions() []levelOption {
	scale := profile.Scale()
	out := make([]levelOption, 0, len(scale))
	for _, l := range scale {
		out = append(out, levelOption{Value: int(l), Label: l.Describe()})
	}
	return out
}

func (s *Server) name(id skills.ID) string {
	if sk, ok := s.graph.ByID(id); ok {
		return sk.Name
	}
	return fmt.Sprintf("skill %d", id)
}

func (s *Server) names(ids []skills.ID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, s.name(id))
	}
	return out
}

func (s *Server) catalogNames() []string {
	all := s.graph.All()
	out := make([]string, 0, len(all))
	for _, sk := range all {
		out = append(out, sk.Name)
	}
	return out
}

func (s *Server) skillRows(p profile.Profile) []skillRow {
	rows := make([]skillRow, 0, len(p.Skills))
	for _, sk := range p.Skills {
		rows = append(rows, skillRow{ID: sk.ID, Name: s.name(sk.ID), Level: int(sk.Level), Years: sk.Years})
	}
	slices.SortFunc(rows, func(a, b skillRow) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return rows
}

func (s *Server) goalView(p profile.Profile, proposal *app.GoalProposal) goalView {
	v := goalView{Text: p.Goal.Text, Has: !p.Goal.IsZero()}
	for _, k := range kindLabels {
		k.Checked = k.Value == p.Goal.Kind || (p.Goal.Kind == "" && k.Value == profile.GoalRole)
		v.Kinds = append(v.Kinds, k)
	}
	reasons := map[skills.ID]string{}
	if proposal != nil {
		v.Source, v.Degraded, v.Warnings = proposal.Source, proposal.Degraded, proposal.Warnings
		for _, t := range proposal.Targets {
			reasons[t.SkillID] = t.Reason
		}
	}
	for _, t := range p.Goal.Targets {
		v.Targets = append(v.Targets, targetView{Name: s.name(t.SkillID), Level: t.Level, Reason: reasons[t.SkillID]})
	}
	return v
}

func (s *Server) chips(items []gap.Item, p profile.Profile) []chipView {
	out := make([]chipView, 0, len(items))
	for _, it := range items {
		out = append(out, chipView{
			ID:    it.SkillID,
			Name:  s.name(it.SkillID),
			Range: fmt.Sprintf("%d→%d", it.Current, it.Required),
			Added: p.Overrides.IsAdded(it.SkillID),
		})
	}
	return out
}

func (s *Server) removedChips(p profile.Profile) []chipView {
	out := make([]chipView, 0, len(p.Overrides.Removed))
	for _, id := range p.Overrides.Removed {
		out = append(out, chipView{ID: id, Name: s.name(id)})
	}
	return out
}

func (s *Server) known(p profile.Profile) []string {
	out := make([]string, 0, len(p.Skills))
	for _, sk := range p.Skills {
		out = append(out, fmt.Sprintf("%s %d", s.name(sk.ID), sk.Level))
	}
	return out
}

func (s *Server) progress(plan app.Plan) progressView {
	total := len(plan.Path.Steps)
	v := progressView{DoneCount: len(plan.Progress.Done), Total: total, HoursLeft: plan.Progress.HoursLeft, HasNext: plan.Progress.HasNext}
	if total > 0 {
		v.Percent = v.DoneCount * 100 / total
	}
	if v.HasNext {
		v.Next = s.name(plan.Progress.Next.SkillID)
	}
	return v
}

func (s *Server) steps(plan app.Plan, p profile.Profile) []stepView {
	done := path.Done(p.Done)
	out := make([]stepView, 0, len(plan.Path.Steps))
	for i, step := range plan.Path.Steps {
		v := stepView{ID: step.SkillID, Order: i + 1, Name: s.name(step.SkillID), Why: s.why(step, plan.Path)}
		shown := step
		if done.Covers(step) {
			v.Done = true
		} else {
			shown = step.From(p.ReachedLevel(step.SkillID))
			v.BlockedBy = s.blocker(step, plan.Path, done)
			v.Ready = v.BlockedBy == ""
		}
		v.Range = fmt.Sprintf("%d→%d", shown.Current, shown.Required)
		v.Hours = shown.Hours
		out = append(out, v)
	}
	return out
}

func (s *Server) why(step path.Step, all path.Path) string {
	switch step.Reason {
	case gap.ReasonTarget:
		return "Goal skill"
	case gap.ReasonAdded:
		return "Added by you"
	}
	var dependents []skills.ID
	for _, other := range all.Steps {
		for _, pre := range other.Prerequisites {
			if pre == step.SkillID {
				dependents = append(dependents, other.SkillID)
			}
		}
	}
	if len(dependents) == 0 {
		return "Prerequisite"
	}
	return "Prerequisite of " + strings.Join(s.names(dependents), ", ")
}

func (s *Server) blocker(step path.Step, all path.Path, done path.Done) string {
	for _, pre := range step.Prerequisites {
		for _, other := range all.Steps {
			if other.SkillID == pre && !done.Covers(other) {
				return s.name(pre)
			}
		}
	}
	return ""
}

func (s *Server) changeView(change app.GoalChange) *changeView {
	d := change.Diff
	v := &changeView{
		Text:        change.Goal.Text,
		Kind:        change.Goal.Kind,
		Carried:     s.names(append(append([]skills.ID{}, d.DoneCarried...), d.PartlyCarried...)),
		Kept:        s.names(d.Kept),
		Added:       s.names(d.Added),
		Dropped:     s.names(d.Dropped),
		Unused:      s.names(d.DoneUnused),
		HoursBefore: d.HoursBefore,
		HoursAfter:  d.HoursAfter,
		Source:      change.Proposal.Source,
		Degraded:    change.Proposal.Degraded,
		Warnings:    change.Proposal.Warnings,
	}
	for _, t := range change.Goal.Targets {
		v.Targets = append(v.Targets, hiddenTarget{ID: t.SkillID, Level: t.Level})
	}
	return v
}
