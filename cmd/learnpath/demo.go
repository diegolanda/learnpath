package main

import (
	"context"
	"fmt"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
)

const (
	demoProfileID = "demo"
	demoLabel     = "Ana Rojas · invented demo profile"
)

func seedDemo(ctx context.Context, profiles app.Store) error {
	if err := profiles.Save(ctx, profile.New(demoProfileID)); err != nil {
		return fmt.Errorf("seed demo: %w", err)
	}
	return nil
}
