package profile

import (
	"errors"
	"fmt"
	"strings"
)

var ErrInvalidStyle = errors.New("working style needs a known learning mode and a summary")

type LearningMode string

const (
	LearnByBuilding LearningMode = "build"
	LearnByReading  LearningMode = "read"
	LearnByExample  LearningMode = "example"
)

func (m LearningMode) Valid() bool {
	return m == LearnByBuilding || m == LearnByReading || m == LearnByExample
}

type WorkingStyle struct {
	LearnsBy   LearningMode `json:"learns_by"`
	TestsFirst bool         `json:"tests_first"`
	SmallSteps bool         `json:"small_steps"`
	Summary    string       `json:"summary"`
}

func (s WorkingStyle) IsZero() bool {
	return s == WorkingStyle{}
}

func (s WorkingStyle) Validate() error {
	if !s.LearnsBy.Valid() {
		return fmt.Errorf("learning mode %q: %w", s.LearnsBy, ErrInvalidStyle)
	}
	if strings.TrimSpace(s.Summary) == "" {
		return fmt.Errorf("empty summary: %w", ErrInvalidStyle)
	}
	return nil
}

func (p Profile) WithStyle(s WorkingStyle) (Profile, error) {
	if err := s.Validate(); err != nil {
		return Profile{}, err
	}
	next := p.clone()
	next.Style = s
	return next, nil
}
