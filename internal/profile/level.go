package profile

import "fmt"

type Level int

const (
	LevelNone Level = iota
	LevelAware
	LevelGuided
	LevelIndependent
	LevelProficient
	LevelExpert
)

const (
	DefaultTargetLevel = LevelIndependent
	PrerequisiteLevel  = LevelGuided
)

var descriptions = [...]string{
	LevelNone:        "None – never used it",
	LevelAware:       "Aware – tutorials or reading",
	LevelGuided:      "Guided – built small things with help",
	LevelIndependent: "Independent – shipped a feature alone",
	LevelProficient:  "Proficient – production experience, designs and reviews",
	LevelExpert:      "Expert – teaches it, knows the internals",
}

func Scale() []Level {
	return []Level{LevelNone, LevelAware, LevelGuided, LevelIndependent, LevelProficient, LevelExpert}
}

func (l Level) Valid() bool {
	return l >= LevelNone && l <= LevelExpert
}

func (l Level) Describe() string {
	if !l.Valid() {
		return fmt.Sprintf("Unknown – level %d is outside %d..%d", l, LevelNone, LevelExpert)
	}
	return fmt.Sprintf("%d %s", l, descriptions[l])
}
