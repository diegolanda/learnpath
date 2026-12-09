package app

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

var (
	ErrUnknownSkill = errors.New("skill is not in the catalog")
	ErrNotInPath    = errors.New("skill is not a step on the learning path")
)

type Service struct {
	graph   *skills.Graph
	store   Store
	agent   Agent
	sources Sources
	answers *answerCache
	status  AgentStatus
	rules   atomic.Bool
}

func (s *Service) WithAgentStatus(status AgentStatus) *Service {
	s.status = status
	return s
}

func (s *Service) AgentStatus() AgentStatus {
	status := s.status
	status.RulesOnly = s.rules.Load()
	return status
}

func (s *Service) TestAgent(ctx context.Context) (Outcome, error) {
	return s.agent.Ping(ctx)
}

func (s *Service) UseRulesOnly(on bool) {
	s.rules.Store(on)
	s.answers.clear()
	s.agent.UseRulesOnly(on)
}

func NewService(graph *skills.Graph, store Store, agent Agent, sources Sources) *Service {
	return &Service{graph: graph, store: store, agent: agent, sources: sources, answers: newAnswerCache(defaultCacheSize)}
}

type Plan struct {
	Path     path.Path     `json:"path"`
	Progress path.Progress `json:"progress"`
}

func (s *Service) Profile(ctx context.Context, id string) (profile.Profile, error) {
	p, err := s.store.Load(ctx, id)
	if errors.Is(err, ErrProfileNotFound) {
		return profile.New(id), nil
	}
	if err != nil {
		return profile.Profile{}, fmt.Errorf("read profile: %w", err)
	}
	return p, nil
}

func (s *Service) SetSkill(ctx context.Context, id string, skill profile.Skill) (profile.Profile, error) {
	if err := s.known(skill.ID); err != nil {
		return profile.Profile{}, fmt.Errorf("set skill: %w", err)
	}
	p, err := s.store.Update(ctx, id, func(p profile.Profile) (profile.Profile, error) {
		if skill.Level == profile.LevelNone {
			return p.WithoutSkill(skill.ID), nil
		}
		return p.WithSkill(skill)
	})
	if err != nil {
		return profile.Profile{}, fmt.Errorf("set skill: %w", err)
	}
	return p, nil
}

func (s *Service) AddSkill(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error) {
	return s.changeOverrides(ctx, id, skillID, "add skill to gap", profile.Overrides.Add)
}

func (s *Service) RemoveSkill(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error) {
	return s.changeOverrides(ctx, id, skillID, "remove skill from gap", profile.Overrides.Remove)
}

func (s *Service) RestoreSkill(ctx context.Context, id string, skillID skills.ID) (profile.Profile, error) {
	return s.changeOverrides(ctx, id, skillID, "restore skill to gap", profile.Overrides.Restore)
}

func (s *Service) changeOverrides(ctx context.Context, id string, skillID skills.ID, action string, change func(profile.Overrides, skills.ID) profile.Overrides) (profile.Profile, error) {
	if err := s.known(skillID); err != nil {
		return profile.Profile{}, fmt.Errorf("%s: %w", action, err)
	}
	p, err := s.store.Update(ctx, id, func(p profile.Profile) (profile.Profile, error) {
		return p.WithOverrides(change(p.Overrides, skillID)), nil
	})
	if err != nil {
		return profile.Profile{}, fmt.Errorf("%s: %w", action, err)
	}
	return p, nil
}

func (s *Service) Gap(ctx context.Context, id string) ([]gap.Item, error) {
	p, err := s.Profile(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("gap: %w", err)
	}
	return gap.Analyze(s.graph, p), nil
}

func (s *Service) Path(ctx context.Context, id string) (Plan, error) {
	p, err := s.Profile(ctx, id)
	if err != nil {
		return Plan{}, fmt.Errorf("path: %w", err)
	}
	return s.plan(p), nil
}

func (s *Service) plan(p profile.Profile) Plan {
	built := s.pathFor(p)
	return Plan{Path: built, Progress: path.Summarize(built, path.Done(p.Done))}
}

func (s *Service) pathFor(p profile.Profile) path.Path {
	return path.Build(s.graph, gap.Analyze(s.graph, p), gap.Priority(p))
}

func (s *Service) known(id skills.ID) error {
	if _, ok := s.graph.ByID(id); !ok {
		return fmt.Errorf("skill id %d: %w", id, ErrUnknownSkill)
	}
	return nil
}
