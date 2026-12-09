package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
)

type GoalChange struct {
	Goal     profile.Goal `json:"goal"`
	Proposal GoalProposal `json:"proposal"`
	Diff     path.Diff    `json:"diff"`
}

type GoalSet struct {
	Profile  profile.Profile `json:"profile"`
	Proposal GoalProposal    `json:"proposal"`
}

func (s *Service) SetGoal(ctx context.Context, id string, kind profile.GoalKind, text string) (GoalSet, error) {
	goal, proposal, err := s.resolveGoal(ctx, kind, text)
	if err != nil {
		return GoalSet{}, fmt.Errorf("set goal: %w", err)
	}
	p, err := s.ApplyGoalChange(ctx, id, goal)
	if err != nil {
		return GoalSet{}, fmt.Errorf("set goal: %w", err)
	}
	return GoalSet{Profile: p, Proposal: proposal}, nil
}

func (s *Service) PreviewGoalChange(ctx context.Context, id string, kind profile.GoalKind, text string) (GoalChange, error) {
	goal, proposal, err := s.resolveGoal(ctx, kind, text)
	if err != nil {
		return GoalChange{}, fmt.Errorf("preview goal change: %w", err)
	}
	current, err := s.Profile(ctx, id)
	if err != nil {
		return GoalChange{}, fmt.Errorf("preview goal change: %w", err)
	}
	changed, err := current.WithGoal(goal)
	if err != nil {
		return GoalChange{}, fmt.Errorf("preview goal change: %w", err)
	}
	diff := path.Compare(s.pathFor(current), s.pathFor(changed), path.Done(current.Done))
	return GoalChange{Goal: goal, Proposal: proposal, Diff: diff}, nil
}

func (s *Service) ApplyGoalChange(ctx context.Context, id string, goal profile.Goal) (profile.Profile, error) {
	if err := s.checkGoal(goal); err != nil {
		return profile.Profile{}, fmt.Errorf("apply goal: %w", err)
	}
	p, err := s.store.Update(ctx, id, func(p profile.Profile) (profile.Profile, error) {
		return p.WithGoal(goal)
	})
	if err != nil {
		return profile.Profile{}, fmt.Errorf("apply goal: %w", err)
	}
	return p, nil
}

func (s *Service) resolveGoal(ctx context.Context, kind profile.GoalKind, text string) (profile.Goal, GoalProposal, error) {
	text = strings.TrimSpace(text)
	if _, err := profile.NewGoal(kind, text, nil); err != nil {
		return profile.Goal{}, GoalProposal{}, fmt.Errorf("check goal: %w", err)
	}
	proposal, err := cached(s.answers, goalKey(kind, text), func() (GoalProposal, error) {
		return s.agent.ResolveGoal(ctx, kind, text)
	})
	if err != nil {
		return profile.Goal{}, GoalProposal{}, fmt.Errorf("resolve goal: %w", err)
	}
	targets := make([]profile.Target, 0, len(proposal.Targets))
	for _, t := range proposal.Targets {
		targets = append(targets, t.Target)
	}
	goal, err := profile.NewGoal(kind, text, targets)
	if err != nil {
		return profile.Goal{}, GoalProposal{}, fmt.Errorf("check proposed goal: %w", err)
	}
	if err := s.checkGoal(goal); err != nil {
		return profile.Goal{}, GoalProposal{}, fmt.Errorf("check proposed goal: %w", err)
	}
	return goal, proposal, nil
}

func (s *Service) checkGoal(goal profile.Goal) error {
	if err := goal.Validate(); err != nil {
		return err
	}
	for _, t := range goal.Targets {
		if err := s.known(t.SkillID); err != nil {
			return fmt.Errorf("goal target: %w", err)
		}
	}
	return nil
}
