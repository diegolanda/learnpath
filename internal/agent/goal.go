package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const maxGoalTargets = 8

var errNoTargets = errors.New("no valid target skill in the answer")

var lowercaseIsNotASkill = map[string]bool{"go": true, "rest": true, "shell": true, "spring": true, "lambda": true}

var pluralIsNotASkill = map[string]bool{"node": true}

type goalAnswer struct {
	Targets []targetAnswer `json:"targets"`
}

type targetAnswer struct {
	SkillID skills.ID     `json:"skill_id"`
	Level   profile.Level `json:"level"`
	Reason  string        `json:"reason"`
}

func (a *Agent) ResolveGoal(ctx context.Context, kind profile.GoalKind, text string) (app.GoalProposal, error) {
	res, err := ask(ctx, a, task[goalAnswer]{
		name:   "resolve goal",
		prompt: a.goalPrompt(kind, text),
		accept: a.acceptGoal,
	})
	if err != nil {
		return app.GoalProposal{}, err
	}
	if !res.ok {
		return a.goalFallback(text, res.outcome), nil
	}
	return app.GoalProposal{Targets: toTargets(res.value), Outcome: res.outcome}, nil
}

func (a *Agent) goalPrompt(kind profile.GoalKind, text string) string {
	return fmt.Sprintf(`You map a learner's goal to skills from a fixed catalog.
The goal is a %s.
%s
%s
Pick at most %d skills the learner must reach for this goal, most important first.
Give each a target level from %d to %d (use %d when unsure) and a one-line reason.
Do not list a prerequisite only because it is a prerequisite; the app adds prerequisites itself.
%s
Answer shape: {"targets":[{"skill_id":12,"level":3,"reason":"one line"}]}
%s`, kind, quoted("goal", text), catalogText(a.graph), maxGoalTargets,
		profile.LevelAware, profile.LevelExpert, profile.DefaultTargetLevel, levelScale(), replyRule)
}

func (a *Agent) acceptGoal(answer goalAnswer) (goalAnswer, []string, error) {
	var kept goalAnswer
	var warnings []string
	seen := map[skills.ID]bool{}
	for _, t := range answer.Targets {
		if _, ok := a.graph.ByID(t.SkillID); !ok {
			warnings = append(warnings, fmt.Sprintf("dropped unknown skill id %d", t.SkillID))
			continue
		}
		target := profile.Target{SkillID: t.SkillID, Level: t.Level}
		if err := target.Validate(); err != nil {
			warnings = append(warnings, fmt.Sprintf("dropped %s: %v", skillName(a.graph, t.SkillID), err))
			continue
		}
		if seen[t.SkillID] || len(kept.Targets) == maxGoalTargets {
			warnings = append(warnings, fmt.Sprintf("dropped extra target %s", skillName(a.graph, t.SkillID)))
			continue
		}
		seen[t.SkillID] = true
		t.Reason = limitText(oneLine(t.Reason), maxReasonText)
		kept.Targets = append(kept.Targets, t)
	}
	if len(kept.Targets) == 0 {
		return kept, warnings, errNoTargets
	}
	return kept, warnings, nil
}

func toTargets(answer goalAnswer) []app.ProposedTarget {
	out := make([]app.ProposedTarget, 0, len(answer.Targets))
	for _, t := range answer.Targets {
		reason := t.Reason
		if reason == "" {
			reason = "no reason given"
		}
		out = append(out, app.ProposedTarget{Target: profile.Target{SkillID: t.SkillID, Level: t.Level}, Reason: reason})
	}
	return out
}

func (a *Agent) goalFallback(text string, outcome app.Outcome) app.GoalProposal {
	var targets []app.ProposedTarget
	for _, s := range namedSkills(a.graph, text) {
		targets = append(targets, app.ProposedTarget{Target: profile.TargetAtDefaultLevel(s.ID), Reason: "named in the goal text"})
	}
	if len(targets) == 0 {
		outcome.Warnings = append(outcome.Warnings, "the goal names no catalog skill; add target skills by hand")
	}
	return app.GoalProposal{Targets: targets, Outcome: outcome}
}

func findSingular(g *skills.Graph, phrase string, oneWord bool) (skills.Skill, bool) {
	for _, form := range singularForms(phrase) {
		if oneWord && isEnglishWord(form, form != phrase) {
			continue
		}
		if s, ok := g.FindByName(form); ok {
			return s, true
		}
	}
	return skills.Skill{}, false
}

func isEnglishWord(form string, stripped bool) bool {
	return lowercaseIsNotASkill[form] || (stripped && pluralIsNotASkill[strings.ToLower(form)])
}

func singularForms(phrase string) []string {
	forms := []string{phrase}
	for _, suffix := range []string{"es", "s"} {
		stem, ok := strings.CutSuffix(phrase, suffix)
		if ok && len(stem) >= 2 && !strings.HasSuffix(stem, " ") {
			forms = append(forms, stem)
		}
	}
	return forms
}

func namedSkills(g *skills.Graph, text string) []skills.Skill {
	const longestName = 3
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune(",;:!?()[]\"'/", r)
	})
	for i, w := range words {
		words[i] = strings.TrimRight(w, ".")
	}
	var found []skills.Skill
	seen := map[skills.ID]bool{}
	for i := 0; i < len(words); i++ {
		for n := min(longestName, len(words)-i); n > 0; n-- {
			phrase := strings.Join(words[i:i+n], " ")
			s, ok := findSingular(g, phrase, n == 1)
			if !ok {
				continue
			}
			if !seen[s.ID] {
				seen[s.ID] = true
				found = append(found, s)
			}
			i += n - 1
			break
		}
	}
	return found
}
