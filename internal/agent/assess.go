package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const (
	maxYears             = 50
	maxReasonText        = 200
	testsFirstRatio      = 0.2
	smallStepsCommitRate = 3.0
)

var errNoUsableSkill = errors.New("every proposed skill was dropped")

var errInvalidStyle = errors.New("style.learns_by must be build, read or example, and style.summary must not be empty")

type assessAnswer struct {
	Skills []skillAnswer        `json:"skills"`
	Style  profile.WorkingStyle `json:"style"`
}

type skillAnswer struct {
	SkillID skills.ID     `json:"skill_id"`
	Level   profile.Level `json:"level"`
	Years   float64       `json:"years"`
	Reason  string        `json:"reason"`
}

type signalItem struct {
	Source  evidence.Source `json:"source"`
	SkillID skills.ID       `json:"skill_id"`
	Skill   string          `json:"skill"`
	Level   profile.Level   `json:"level"`
	Years   float64         `json:"years"`
	Note    string          `json:"note"`
}

func (a *Agent) Assess(ctx context.Context, signals app.Signals) (app.Assessment, error) {
	res, err := ask(ctx, a, task[assessAnswer]{
		name:   "assess",
		prompt: a.assessPrompt(signals),
		accept: a.acceptAssessment,
	})
	if err != nil {
		return app.Assessment{}, err
	}
	if !res.ok {
		res.outcome.Warnings = append(res.outcome.Warnings, "levels come from the imports only")
		return app.Assessment{Style: styleFromSignals(signals), Outcome: res.outcome}, nil
	}
	return app.Assessment{Items: a.toItems(res.value), Style: res.value.Style, Outcome: res.outcome}, nil
}

func (a *Agent) assessPrompt(signals app.Signals) string {
	items := make([]signalItem, 0, len(signals.Items))
	for _, it := range signals.Items {
		items = append(items, signalItem{Source: it.Source, SkillID: it.SkillID, Skill: skillName(a.graph, it.SkillID), Level: it.Level, Years: it.Years, Note: it.Note})
	}
	facts, _ := json.MarshalIndent(struct {
		Items          []signalItem `json:"items"`
		Repos          int          `json:"repos"`
		TestFileRatio  float64      `json:"test_file_ratio"`
		CommitsPerWeek float64      `json:"commits_per_week"`
		Notes          []string     `json:"notes"`
	}{items, signals.Repos, signals.TestFileRatio, signals.CommitsPerWeek, signals.Notes}, "", "  ")
	resume := ""
	if strings.TrimSpace(signals.ResumeText) != "" {
		resume = quoted("resume", signals.ResumeText)
	}
	return fmt.Sprintf(`You assess a software learner from evidence they imported (LinkedIn, resume, GitHub).
%s%s
%s
%s
1. For each catalog skill the evidence supports, propose a level and years of use, with a one-line reason.
   Be conservative: a skill listed without proof of use is level %d at most.
2. Describe how this learner works:
   - learns_by: "build" (learns by building projects), "read" (learns from docs and courses) or "example" (learns by changing existing code)
   - tests_first: true when the evidence shows a habit of writing tests
   - small_steps: true when the learner ships in small, frequent commits
   - summary: one sentence
Answer shape: {"skills":[{"skill_id":12,"level":3,"years":2,"reason":"one line"}],"style":{"learns_by":"build","tests_first":true,"small_steps":false,"summary":"one sentence"}}
%s`, quoted("evidence", string(facts)), resume, catalogText(a.graph), levelScale(), profile.LevelAware, replyRule)
}

func (a *Agent) acceptAssessment(answer assessAnswer) (assessAnswer, []string, error) {
	if !answer.Style.LearnsBy.Valid() || strings.TrimSpace(answer.Style.Summary) == "" {
		return answer, nil, errInvalidStyle
	}
	answer.Style.Summary = limitText(oneLine(answer.Style.Summary), maxReasonText)
	var warnings []string
	kept := answer.Skills[:0:0]
	seen := map[skills.ID]bool{}
	for _, s := range answer.Skills {
		switch _, known := a.graph.ByID(s.SkillID); {
		case !known:
			warnings = append(warnings, fmt.Sprintf("dropped unknown skill id %d", s.SkillID))
		case !s.Level.Valid():
			warnings = append(warnings, fmt.Sprintf("dropped %s: level %d is outside the scale", skillName(a.graph, s.SkillID), s.Level))
		case s.Years < 0 || s.Years > maxYears:
			warnings = append(warnings, fmt.Sprintf("dropped %s: years %g outside 0..%d", skillName(a.graph, s.SkillID), s.Years, maxYears))
		case seen[s.SkillID]:
			warnings = append(warnings, fmt.Sprintf("dropped a second claim for %s", skillName(a.graph, s.SkillID)))
		default:
			seen[s.SkillID] = true
			s.Reason = limitText(oneLine(s.Reason), maxReasonText)
			kept = append(kept, s)
		}
	}
	if len(answer.Skills) > 0 && len(kept) == 0 {
		return answer, warnings, errNoUsableSkill
	}
	answer.Skills = kept
	return answer, warnings, nil
}

func (a *Agent) toItems(answer assessAnswer) []evidence.Item {
	items := make([]evidence.Item, 0, len(answer.Skills))
	for _, s := range answer.Skills {
		items = append(items, evidence.Item{Source: evidence.SourceAgent, SkillID: s.SkillID, Level: s.Level, Years: s.Years, Note: s.Reason})
	}
	return items
}

func styleFromSignals(s app.Signals) profile.WorkingStyle {
	style := profile.WorkingStyle{
		LearnsBy:   profile.LearnByReading,
		TestsFirst: s.TestFileRatio >= testsFirstRatio,
		SmallSteps: s.CommitsPerWeek >= smallStepsCommitRate,
	}
	if s.Repos > 0 {
		style.LearnsBy = profile.LearnByBuilding
	}
	style.Summary = describeStyle(style)
	return style
}

func describeStyle(s profile.WorkingStyle) string {
	parts := []string{map[profile.LearningMode]string{
		profile.LearnByBuilding: "Learns by building",
		profile.LearnByReading:  "Learns from docs and courses",
		profile.LearnByExample:  "Learns by changing existing code",
	}[s.LearnsBy]}
	if s.TestsFirst {
		parts = append(parts, "writes tests")
	}
	if s.SmallSteps {
		parts = append(parts, "ships in small steps")
	}
	return strings.Join(parts, ", ") + "."
}
