package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

var (
	ErrGitHubOff   = errors.New("GitHub import is not set up")
	ErrLinkedInOff = errors.New("LinkedIn import is not set up")
	ErrResumeOff   = errors.New("resume import is not set up")
)

type Import struct {
	Origin         evidence.Source      `json:"origin"`
	Positions      int                  `json:"positions"`
	Username       string               `json:"username"`
	Repos          int                  `json:"repos"`
	Proposal       evidence.Proposal    `json:"proposal"`
	Style          profile.WorkingStyle `json:"style"`
	GitHubWarnings []string             `json:"github_warnings"`
	Outcome
}

type Accepted struct {
	Skills []profile.Skill      `json:"skills"`
	Style  profile.WorkingStyle `json:"style"`
}

func (s *Service) ImportGitHub(ctx context.Context, username string) (Import, error) {
	if s.sources.GitHub == nil {
		return Import{}, fmt.Errorf("import from GitHub: %w", ErrGitHubOff)
	}
	username = strings.TrimSpace(username)
	signals, err := s.sources.GitHub.Fetch(ctx, username)
	if err != nil {
		return Import{}, fmt.Errorf("import from GitHub: %w", err)
	}
	assessment, err := s.agent.Assess(ctx, signals)
	if err != nil {
		return Import{}, fmt.Errorf("assess GitHub evidence: %w", err)
	}
	items := append(slices.Clone(signals.Items), assessment.Items...)
	return Import{
		Origin:         evidence.SourceGitHub,
		Username:       username,
		Repos:          signals.Repos,
		Proposal:       evidence.Merge(s.graph, items),
		Style:          assessment.Style,
		GitHubWarnings: slices.Clone(signals.Warnings),
		Outcome:        assessment.Outcome,
	}, nil
}

func (s *Service) ImportLinkedIn(ctx context.Context, archive io.ReaderAt, size int64) (Import, error) {
	if s.sources.LinkedIn == nil {
		return Import{}, fmt.Errorf("import from LinkedIn: %w", ErrLinkedInOff)
	}
	signals, err := s.sources.LinkedIn.Read(ctx, archive, size)
	if err != nil {
		return Import{}, fmt.Errorf("import from LinkedIn: %w", err)
	}
	return Import{
		Origin:    evidence.SourceLinkedIn,
		Positions: signals.Positions,
		Proposal:  evidence.Merge(s.graph, signals.Items),
		Outcome:   Outcome{Source: string(evidence.SourceLinkedIn), Warnings: slices.Clone(signals.Warnings)},
	}, nil
}

func (s *Service) ImportResume(ctx context.Context, text string) (Import, error) {
	if s.sources.Resume == nil {
		return Import{}, fmt.Errorf("import resume: %w", ErrResumeOff)
	}
	signals, err := s.sources.Resume.Read(ctx, text)
	if err != nil {
		return Import{}, fmt.Errorf("import resume: %w", err)
	}
	assessment, err := s.agent.Assess(ctx, signals)
	if err != nil {
		return Import{}, fmt.Errorf("assess resume: %w", err)
	}
	style := assessment.Style
	if assessment.Degraded {
		style = profile.WorkingStyle{}
	}
	return Import{
		Origin:   evidence.SourceResume,
		Proposal: evidence.Merge(s.graph, append(slices.Clone(signals.Items), assessment.Items...)),
		Style:    style,
		Outcome:  assessment.Outcome,
	}, nil
}

func (s *Service) AcceptImport(ctx context.Context, id string, accepted Accepted) (profile.Profile, error) {
	if err := s.checkAccepted(accepted); err != nil {
		return profile.Profile{}, fmt.Errorf("accept import: %w", err)
	}
	p, err := s.store.Update(ctx, id, func(p profile.Profile) (profile.Profile, error) {
		var err error
		for _, skill := range accepted.Skills {
			if skill.Level == profile.LevelNone {
				continue
			}
			if p, err = p.WithSkill(skill); err != nil {
				return profile.Profile{}, err
			}
		}
		if accepted.Style.IsZero() {
			return p, nil
		}
		return p.WithStyle(accepted.Style)
	})
	if err != nil {
		return profile.Profile{}, fmt.Errorf("accept import: %w", err)
	}
	return p, nil
}

func (s *Service) checkAccepted(accepted Accepted) error {
	seen := map[skills.ID]bool{}
	for _, skill := range accepted.Skills {
		if err := s.known(skill.ID); err != nil {
			return err
		}
		if err := skill.Validate(); err != nil {
			return err
		}
		if seen[skill.ID] {
			return fmt.Errorf("skill %d: %w", skill.ID, profile.ErrDuplicateSkill)
		}
		seen[skill.ID] = true
	}
	if accepted.Style.IsZero() {
		return nil
	}
	return accepted.Style.Validate()
}
