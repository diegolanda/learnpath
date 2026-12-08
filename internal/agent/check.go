package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/path"
)

const (
	maxMissingItems = 5
	maxCheckText    = 300
)

var (
	errNoReason         = errors.New("reason must not be empty")
	errDoneWithMissing  = errors.New("done is true but missing lists items")
	errNotDoneNoMissing = errors.New("done is false but missing is empty")
)

type checkAnswer struct {
	Done    bool     `json:"done"`
	Reason  string   `json:"reason"`
	Missing []string `json:"missing"`
}

func (a *Agent) CheckDone(ctx context.Context, step path.Step, evidenceText string) (app.DoneCheck, error) {
	res, err := ask(ctx, a, task[checkAnswer]{
		name:   "check done",
		prompt: a.checkPrompt(step, evidenceText),
		accept: acceptCheck,
	})
	if err != nil {
		return app.DoneCheck{}, err
	}
	if !res.ok {
		return a.checkFallback(step, evidenceText, res.outcome), nil
	}
	return app.DoneCheck{Done: res.value.Done, Reason: res.value.Reason, Missing: res.value.Missing, Outcome: res.outcome}, nil
}

func (a *Agent) checkPrompt(step path.Step, evidenceText string) string {
	return fmt.Sprintf(`You check whether a learner finished one step of a learning path.
Skill: %s
Target level: %s
%s
%s
Decide if the learner's evidence shows the target level. Be strict: a plan or a promise is not evidence.
- done: true only when the evidence shows the target level
- reason: one sentence
- missing: what the learner still has to show; empty when done is true
Answer shape: {"done":false,"reason":"one sentence","missing":["item"]}
%s`, skillName(a.graph, step.SkillID), step.Required.Describe(), levelScale(), quoted("evidence", evidenceText), replyRule)
}

func acceptCheck(answer checkAnswer) (checkAnswer, []string, error) {
	answer.Reason = limitText(oneLine(answer.Reason), maxCheckText)
	missing := answer.Missing[:0:0]
	for _, m := range answer.Missing {
		if line := limitText(oneLine(m), maxCheckText); line != "" && len(missing) < maxMissingItems {
			missing = append(missing, line)
		}
	}
	answer.Missing = missing
	switch {
	case answer.Reason == "":
		return answer, nil, errNoReason
	case answer.Done && len(missing) > 0:
		return answer, nil, errDoneWithMissing
	case !answer.Done && len(missing) == 0:
		return answer, nil, errNotDoneNoMissing
	}
	return answer, nil, nil
}

func (a *Agent) checkFallback(step path.Step, evidenceText string, outcome app.Outcome) app.DoneCheck {
	name := skillName(a.graph, step.SkillID)
	missing := []string{fmt.Sprintf("a review of your work against level %s", step.Required.Describe())}
	if !mentions(evidenceText, name) {
		missing = append(missing, fmt.Sprintf("evidence that names %s", name))
	}
	return app.DoneCheck{
		Reason:  "The automatic check is not available. Compare your work with the done-when criterion, then mark the step done yourself.",
		Missing: missing,
		Outcome: outcome,
	}
}

func mentions(text, name string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(name))
}
