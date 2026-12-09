package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
)

const (
	maxLearnItems = 5
	maxBriefText  = 400
)

var errIncompleteBrief = errors.New("learn, practice and done_when must all be filled")

type briefAnswer struct {
	Learn    []string `json:"learn"`
	Practice string   `json:"practice"`
	DoneWhen string   `json:"done_when"`
}

func (a *Agent) StepBrief(ctx context.Context, step path.Step, learner profile.Profile, style profile.WorkingStyle) (app.Brief, error) {
	res, err := ask(ctx, a, task[briefAnswer]{
		name:   "step brief",
		prompt: a.briefPrompt(step, learner, style),
		accept: acceptBrief,
	})
	if err != nil {
		return app.Brief{}, err
	}
	if !res.ok {
		return a.briefFallback(step, style, res.outcome), nil
	}
	return app.Brief{Learn: res.value.Learn, Practice: res.value.Practice, DoneWhen: res.value.DoneWhen, Outcome: res.outcome}, nil
}

func (a *Agent) briefPrompt(step path.Step, learner profile.Profile, style profile.WorkingStyle) string {
	var known strings.Builder
	for _, s := range learner.Skills {
		fmt.Fprintf(&known, "- %s: %s\n", skillName(a.graph, s.ID), s.Level.Describe())
	}
	return fmt.Sprintf(`You write a short brief for one step of a learning path.
Skill: %s
Current level: %s
Target level: %s
Prerequisites: %s
Estimated hours: %d
Skills the learner already has:
%s
%s%s%s
Write:
- learn: 3 to 5 short items the learner must learn to reach the target level
- practice: one practice task that fits how the learner works and uses skills they already have
- done_when: one checkable sentence that says when the step is done
Answer shape: {"learn":["item"],"practice":"one task","done_when":"one sentence"}
%s`, skillName(a.graph, step.SkillID), step.Current.Describe(), step.Required.Describe(),
		a.names(step), step.Hours, known.String(), quoted("goal", learner.Goal.Text), quoted("working_style", styleText(style)), levelScale(), replyRule)
}

func acceptBrief(answer briefAnswer) (briefAnswer, []string, error) {
	learn := answer.Learn[:0:0]
	for _, item := range answer.Learn {
		if line := limitText(oneLine(item), maxBriefText); line != "" && len(learn) < maxLearnItems {
			learn = append(learn, line)
		}
	}
	answer.Learn = learn
	answer.Practice = limitText(answer.Practice, maxBriefText)
	answer.DoneWhen = limitText(answer.DoneWhen, maxBriefText)
	if len(learn) == 0 || answer.Practice == "" || answer.DoneWhen == "" {
		return answer, nil, errIncompleteBrief
	}
	return answer, nil, nil
}

func (a *Agent) names(step path.Step) string {
	if len(step.Prerequisites) == 0 {
		return "none"
	}
	names := make([]string, 0, len(step.Prerequisites))
	for _, id := range step.Prerequisites {
		names = append(names, skillName(a.graph, id))
	}
	return strings.Join(names, ", ")
}

func styleText(style profile.WorkingStyle) string {
	if !style.LearnsBy.Valid() {
		return "unknown"
	}
	if style.Summary != "" {
		return style.Summary
	}
	return describeStyle(style)
}

func (a *Agent) briefFallback(step path.Step, style profile.WorkingStyle, outcome app.Outcome) app.Brief {
	name := skillName(a.graph, step.SkillID)
	learn := []string{fmt.Sprintf("Move %s from level %s to level %s.", name, step.Current.Describe(), step.Required.Describe())}
	if len(step.Prerequisites) > 0 {
		learn = append(learn, fmt.Sprintf("Build on %s.", a.names(step)))
	}
	return app.Brief{
		Learn:    learn,
		Practice: practiceFor(name, style),
		DoneWhen: fmt.Sprintf("You can show work in %s that matches level %s.", name, step.Required.Describe()),
		Outcome:  outcome,
	}
}

func practiceFor(name string, style profile.WorkingStyle) string {
	task := map[profile.LearningMode]string{
		profile.LearnByReading: "Read the official %s guide, then write one working example and a one-page summary.",
		profile.LearnByExample: "Run an open-source %s example, then change one feature in it.",
	}[style.LearnsBy]
	if task == "" {
		task = "Build a small %s project that you can finish in one sitting."
	}
	practice := fmt.Sprintf(task, name)
	if style.TestsFirst {
		practice += " Write the tests first."
	}
	if style.SmallSteps {
		practice += " Commit after each small change."
	}
	return practice
}
