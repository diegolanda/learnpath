package main

import (
	"context"
	"fmt"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const (
	demoProfileID = "demo"
	demoLabel     = "Ana Rojas · invented demo profile"
)

type demoSkill struct {
	name  string
	level profile.Level
	years float64
}

var demoSkills = []demoSkill{
	{"TypeScript", profile.LevelProficient, 6},
	{"JavaScript", profile.LevelExpert, 8},
	{"React.js", profile.LevelProficient, 5},
	{"Node.js", profile.LevelIndependent, 5},
	{"SQL", profile.LevelIndependent, 6},
	{"Git", profile.LevelProficient, 6},
	{"Jest", profile.LevelIndependent, 4},
	{"GitHub Actions", profile.LevelIndependent, 3},
	{"Docker", profile.LevelAware, 1},
}

func seedDemo(ctx context.Context, graph *skills.Graph, profiles app.Store) error {
	p := profile.New(demoProfileID)
	for _, s := range demoSkills {
		sk, ok := graph.FindByName(s.name)
		if !ok {
			return fmt.Errorf("seed demo: skill %q: %w", s.name, app.ErrUnknownSkill)
		}
		next, err := p.WithSkill(profile.Skill{ID: sk.ID, Level: s.level, Years: s.years})
		if err != nil {
			return fmt.Errorf("seed demo: %w", err)
		}
		p = next
	}
	if err := profiles.Save(ctx, p); err != nil {
		return fmt.Errorf("seed demo: %w", err)
	}
	return nil
}
