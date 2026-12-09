package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

var (
	ErrStepDone    = errors.New("step is already done")
	ErrStepChanged = errors.New("step changed while it was checked")
)

type StepCheck struct {
	Check   DoneCheck       `json:"check"`
	Marked  bool            `json:"marked"`
	Profile profile.Profile `json:"profile"`
}

func (s *Service) MarkDone(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error) {
	p, err := s.markDone(ctx, id, skillID, func(path.Step) error { return nil })
	if err != nil {
		return profile.Profile{}, fmt.Errorf("mark done: %w", err)
	}
	return p, nil
}

func (s *Service) markDone(ctx context.Context, id string, skillID skills.ID, accept func(path.Step) error) (profile.Profile, error) {
	if err := s.known(skillID); err != nil {
		return profile.Profile{}, err
	}
	return s.store.Update(ctx, id, func(p profile.Profile) (profile.Profile, error) {
		step, err := s.stepOf(p, skillID)
		if err != nil {
			return profile.Profile{}, err
		}
		if err := accept(step); err != nil {
			return profile.Profile{}, err
		}
		return p.MarkDone(skillID, max(p.ReachedLevel(skillID), step.Required))
	})
}

func (s *Service) UnmarkDone(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error) {
	if err := s.known(skillID); err != nil {
		return profile.Profile{}, fmt.Errorf("unmark done: %w", err)
	}
	p, err := s.store.Update(ctx, id, func(p profile.Profile) (profile.Profile, error) {
		return p.UnmarkDone(skillID), nil
	})
	if err != nil {
		return profile.Profile{}, fmt.Errorf("unmark done: %w", err)
	}
	return p, nil
}

func (s *Service) StepBrief(ctx context.Context, id string, skillID skills.ID) (Brief, error) {
	p, step, err := s.openStep(ctx, id, skillID)
	if err != nil {
		return Brief{}, fmt.Errorf("step brief: %w", err)
	}
	style := WorkingStyle{}
	brief, err := cached(s.answers, briefKey(step, p, style), func() (Brief, error) {
		return s.agent.StepBrief(ctx, step, p, style)
	})
	if err != nil {
		return Brief{}, fmt.Errorf("step brief: %w", err)
	}
	return brief, nil
}

func (s *Service) CheckDone(ctx context.Context, id string, skillID skills.ID, evidenceText string) (StepCheck, error) {
	p, step, err := s.openStep(ctx, id, skillID)
	if err != nil {
		return StepCheck{}, fmt.Errorf("check done: %w", err)
	}
	check, err := s.agent.CheckDone(ctx, step, strings.TrimSpace(evidenceText))
	if err != nil {
		return StepCheck{}, fmt.Errorf("check done: %w", err)
	}
	if !check.Done || check.Degraded {
		return StepCheck{Check: check, Profile: p}, nil
	}
	marked, err := s.markDone(ctx, id, skillID, func(fresh path.Step) error {
		if fresh.Required != step.Required {
			return ErrStepChanged
		}
		return nil
	})
	if err != nil {
		return StepCheck{}, fmt.Errorf("check done: %w", err)
	}
	return StepCheck{Check: check, Marked: true, Profile: marked}, nil
}

func (s *Service) openStep(ctx context.Context, id string, skillID skills.ID) (profile.Profile, path.Step, error) {
	if err := s.known(skillID); err != nil {
		return profile.Profile{}, path.Step{}, err
	}
	p, err := s.Profile(ctx, id)
	if err != nil {
		return profile.Profile{}, path.Step{}, err
	}
	step, err := s.stepOf(p, skillID)
	if err != nil {
		return profile.Profile{}, path.Step{}, err
	}
	if path.Done(p.Done).Covers(step) {
		return profile.Profile{}, path.Step{}, fmt.Errorf("skill id %d: %w", skillID, ErrStepDone)
	}
	return p, step.From(p.ReachedLevel(skillID)), nil
}

func (s *Service) stepOf(p profile.Profile, skillID skills.ID) (path.Step, error) {
	for _, step := range s.pathFor(p).Steps {
		if step.SkillID == skillID {
			return step, nil
		}
	}
	return path.Step{}, fmt.Errorf("skill id %d: %w", skillID, ErrNotInPath)
}
