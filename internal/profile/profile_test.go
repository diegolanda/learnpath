package profile_test

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
	"testing"

	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

func TestLearnerConfirmsSkillsIntoTheProfile(t *testing.T) {
	t.Run("given an empty profile", func(t *testing.T) {
		golang := skillID(t, "Go")
		typescript := skillID(t, "TypeScript")
		empty := profile.New("learner-1")

		t.Run("when the learner accepts two skills", func(t *testing.T) {
			t.Run("then both are stored with their level and years", func(t *testing.T) {
				// arrange
				first := profile.Skill{ID: typescript, Level: 4, Years: 5}
				second := profile.Skill{ID: golang, Level: 1, Years: 0.5}

				// act
				p := mustWithSkill(t, mustWithSkill(t, empty, first), second)

				// assert
				if p.LevelOf(typescript) != 4 || p.LevelOf(golang) != 1 {
					t.Fatalf("levels = %d, %d; want 4, 1", p.LevelOf(typescript), p.LevelOf(golang))
				}
				if len(p.Skills) != 2 || p.Skills[0].ID > p.Skills[1].ID {
					t.Fatalf("skills = %v; want two skills ordered by id", p.Skills)
				}
			})

			t.Run("then the original profile is unchanged", func(t *testing.T) {
				// arrange
				accepted := profile.Skill{ID: golang, Level: 2}

				// act
				_ = mustWithSkill(t, empty, accepted)

				// assert
				if len(empty.Skills) != 0 {
					t.Fatalf("original profile changed: %v", empty.Skills)
				}
			})
		})

		t.Run("when the learner edits a skill they already accepted", func(t *testing.T) {
			t.Run("then the new level replaces the old one", func(t *testing.T) {
				// arrange
				p := mustWithSkill(t, empty, profile.Skill{ID: golang, Level: 1})

				// act
				p = mustWithSkill(t, p, profile.Skill{ID: golang, Level: 3, Years: 1})

				// assert
				if len(p.Skills) != 1 || p.LevelOf(golang) != 3 {
					t.Fatalf("skills = %v; want one Go skill at level 3", p.Skills)
				}
			})
		})

		t.Run("when the learner removes a skill", func(t *testing.T) {
			t.Run("then its level drops to zero", func(t *testing.T) {
				// arrange
				p := mustWithSkill(t, empty, profile.Skill{ID: golang, Level: 3})

				// act
				p = p.WithoutSkill(golang)

				// assert
				if p.LevelOf(golang) != profile.LevelNone {
					t.Fatalf("LevelOf after remove = %d; want 0", p.LevelOf(golang))
				}
			})
		})

		t.Run("when the learner enters an invalid skill", func(t *testing.T) {
			cases := []struct {
				name  string
				skill profile.Skill
				want  error
			}{
				{name: "level above 5", skill: profile.Skill{ID: golang, Level: 6}, want: profile.ErrLevelOutOfRange},
				{name: "negative level", skill: profile.Skill{ID: golang, Level: -1}, want: profile.ErrLevelOutOfRange},
				{name: "negative years", skill: profile.Skill{ID: golang, Level: 2, Years: -1}, want: profile.ErrInvalidYears},
				{name: "years that are not a number", skill: profile.Skill{ID: golang, Level: 2, Years: math.NaN()}, want: profile.ErrInvalidYears},
				{name: "infinite years", skill: profile.Skill{ID: golang, Level: 2, Years: math.Inf(1)}, want: profile.ErrInvalidYears},
			}
			for _, tc := range cases {
				t.Run("then "+tc.name+" is rejected", func(t *testing.T) {
					// arrange
					candidate := tc.skill

					// act
					_, err := empty.WithSkill(candidate)

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("WithSkill error = %v; want %v", err, tc.want)
					}
				})
			}
		})
	})
}

func TestLearnerSetsAGoal(t *testing.T) {
	t.Run("given a learner who wants to move to Go", func(t *testing.T) {
		golang := skillID(t, "Go")
		docker := skillID(t, "Docker")

		t.Run("when they pick a stack goal with default levels", func(t *testing.T) {
			t.Run("then each target asks for level 3", func(t *testing.T) {
				// arrange
				targets := []profile.Target{profile.TargetAtDefaultLevel(golang), profile.TargetAtDefaultLevel(docker)}

				// act
				goal, err := profile.NewGoal(profile.GoalStack, "  Backend in Go  ", targets)

				// assert
				if err != nil {
					t.Fatalf("NewGoal: %v", err)
				}
				if goal.Text != "Backend in Go" || len(goal.Targets) != 2 || goal.Targets[0].Level != profile.DefaultTargetLevel {
					t.Fatalf("goal = %+v; want trimmed text and two level-3 targets", goal)
				}
			})

			t.Run("then the goal is kept on the profile", func(t *testing.T) {
				// arrange
				goal, err := profile.NewGoal(profile.GoalRole, "Backend engineer", []profile.Target{profile.TargetAtDefaultLevel(golang)})
				if err != nil {
					t.Fatalf("NewGoal: %v", err)
				}

				// act
				p, err := profile.New("learner-1").WithGoal(goal)

				// assert
				if err != nil {
					t.Fatalf("WithGoal: %v", err)
				}
				if p.Goal.Kind != profile.GoalRole || p.Goal.Targets[0].SkillID != golang {
					t.Fatalf("profile goal = %+v; want the role goal", p.Goal)
				}
			})
		})

		t.Run("when the caller changes the targets after saving the goal", func(t *testing.T) {
			t.Run("then the profile keeps the saved targets", func(t *testing.T) {
				// arrange
				goal, err := profile.NewGoal(profile.GoalStack, "Go", []profile.Target{profile.TargetAtDefaultLevel(golang)})
				if err != nil {
					t.Fatalf("NewGoal: %v", err)
				}
				p, err := profile.New("learner-1").WithGoal(goal)
				if err != nil {
					t.Fatalf("WithGoal: %v", err)
				}

				// act
				goal.Targets[0] = profile.TargetAtDefaultLevel(docker)

				// assert
				if p.Goal.Targets[0].SkillID != golang {
					t.Fatalf("profile goal changed: %+v", p.Goal)
				}
			})
		})

		t.Run("when a goal built by hand skips NewGoal", func(t *testing.T) {
			t.Run("then the profile rejects it", func(t *testing.T) {
				// arrange
				goal := profile.Goal{Kind: "hobby", Text: "Go"}

				// act
				_, err := profile.New("learner-1").WithGoal(goal)

				// assert
				if !errors.Is(err, profile.ErrUnknownGoalKind) {
					t.Fatalf("WithGoal error = %v; want %v", err, profile.ErrUnknownGoalKind)
				}
			})
		})

		t.Run("when the goal is invalid", func(t *testing.T) {
			cases := []struct {
				name    string
				kind    profile.GoalKind
				text    string
				targets []profile.Target
				want    error
			}{
				{name: "unknown kind", kind: "hobby", text: "Go", want: profile.ErrUnknownGoalKind},
				{name: "blank text", kind: profile.GoalProject, text: "   ", want: profile.ErrEmptyGoal},
				{name: "target level above 5", kind: profile.GoalStack, text: "Go", targets: []profile.Target{{SkillID: golang, Level: 9}}, want: profile.ErrLevelOutOfRange},
				{name: "target level 0", kind: profile.GoalStack, text: "Go", targets: []profile.Target{{SkillID: golang, Level: 0}}, want: profile.ErrLevelOutOfRange},
				{name: "target without a skill id", kind: profile.GoalStack, text: "Go", targets: []profile.Target{{Level: 3}}, want: profile.ErrInvalidTarget},
				{name: "same skill twice", kind: profile.GoalStack, text: "Go", targets: []profile.Target{profile.TargetAtDefaultLevel(golang), {SkillID: golang, Level: 4}}, want: profile.ErrDuplicateTarget},
			}
			for _, tc := range cases {
				t.Run("then "+tc.name+" is rejected", func(t *testing.T) {
					// arrange
					targets := tc.targets

					// act
					_, err := profile.NewGoal(tc.kind, tc.text, targets)

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("NewGoal error = %v; want %v", err, tc.want)
					}
				})
			}
		})
	})
}

func TestLearnerAdjustsTheGapByHand(t *testing.T) {
	t.Run("given no overrides", func(t *testing.T) {
		docker := skillID(t, "Docker")
		var none profile.Overrides

		t.Run("when the learner adds a skill", func(t *testing.T) {
			t.Run("then it is marked added", func(t *testing.T) {
				// arrange
				o := none

				// act
				o = o.Add(docker)

				// assert
				if !o.IsAdded(docker) || o.IsRemoved(docker) {
					t.Fatalf("overrides = %+v; want docker added only", o)
				}
			})
		})

		t.Run("when the learner removes a skill they added", func(t *testing.T) {
			t.Run("then it is only marked removed", func(t *testing.T) {
				// arrange
				o := none.Add(docker)

				// act
				o = o.Remove(docker)

				// assert
				if o.IsAdded(docker) || !o.IsRemoved(docker) {
					t.Fatalf("overrides = %+v; want docker removed only", o)
				}
			})
		})

		t.Run("when the learner removes a skill and then adds it back", func(t *testing.T) {
			t.Run("then it is only marked added", func(t *testing.T) {
				// arrange
				o := none.Remove(docker)

				// act
				o = o.Add(docker)

				// assert
				if !o.IsAdded(docker) || o.IsRemoved(docker) {
					t.Fatalf("overrides = %+v; want docker added only", o)
				}
			})
		})

		t.Run("when the learner restores a skill they removed", func(t *testing.T) {
			t.Run("then it is neither removed nor added", func(t *testing.T) {
				// arrange
				o := none.Remove(docker)

				// act
				o = o.Restore(docker)

				// assert
				if o.IsAdded(docker) || o.IsRemoved(docker) {
					t.Fatalf("overrides = %+v; want docker back to no override", o)
				}
			})
		})

		t.Run("when the learner adds the same skill twice", func(t *testing.T) {
			t.Run("then it appears once", func(t *testing.T) {
				// arrange
				o := none.Add(docker)

				// act
				o = o.Add(docker)

				// assert
				if len(o.Added) != 1 {
					t.Fatalf("added = %v; want one entry", o.Added)
				}
			})
		})

		t.Run("when the overrides are saved on the profile and then changed", func(t *testing.T) {
			t.Run("then the profile keeps the saved overrides", func(t *testing.T) {
				// arrange
				saved := none.Add(docker)
				p := profile.New("learner-1").WithOverrides(saved)

				// act
				saved.Added[0] = 0

				// assert
				if !p.Overrides.IsAdded(docker) {
					t.Fatalf("profile overrides changed: %+v", p.Overrides)
				}
			})
		})
	})
}

func TestLearnerMarksStepsDone(t *testing.T) {
	t.Run("given a profile with no finished steps", func(t *testing.T) {
		golang := skillID(t, "Go")
		p := profile.New("learner-1")

		t.Run("when the learner marks a step done at level 2, then again at level 3", func(t *testing.T) {
			t.Run("then the step is done once, at the latest level reached", func(t *testing.T) {
				// arrange
				start := p

				// act
				done := mustMarkDone(t, mustMarkDone(t, start, golang, profile.LevelGuided), golang, profile.LevelIndependent)

				// assert
				if !maps.Equal(done.Done, map[skills.ID]profile.Level{golang: profile.LevelIndependent}) {
					t.Fatalf("done = %v; want only Go at level 3", done.Done)
				}
				if start.ReachedLevel(golang) != profile.LevelNone {
					t.Fatalf("original profile changed: %v", start.Done)
				}
			})
		})

		t.Run("when the learner marks a step done at level 0", func(t *testing.T) {
			t.Run("then it is rejected as out of range", func(t *testing.T) {
				// arrange
				start := p

				// act
				_, err := start.MarkDone(golang, profile.LevelNone)

				// assert
				if !errors.Is(err, profile.ErrLevelOutOfRange) {
					t.Fatalf("err = %v; want ErrLevelOutOfRange", err)
				}
			})
		})
	})
}

func TestLearnerUndoesAFinishedStep(t *testing.T) {
	t.Run("given a step marked done", func(t *testing.T) {
		golang := skillID(t, "Go")
		done := mustMarkDone(t, profile.New("learner-1"), golang, profile.LevelGuided)

		t.Run("when the learner unmarks it", func(t *testing.T) {
			t.Run("then it is no longer done", func(t *testing.T) {
				// arrange
				start := done

				// act
				undone := start.UnmarkDone(golang)

				// assert
				if undone.ReachedLevel(golang) != profile.LevelNone || start.ReachedLevel(golang) != profile.LevelGuided {
					t.Fatalf("undone = %v, start = %v; want only start done", undone.Done, start.Done)
				}
			})
		})
	})
}

func TestLearnerReopensASavedProfile(t *testing.T) {
	t.Run("given a profile with skills, a goal, overrides and finished steps", func(t *testing.T) {
		golang := skillID(t, "Go")
		docker := skillID(t, "Docker")
		goal, err := profile.NewGoal(profile.GoalStack, "Go", []profile.Target{profile.TargetAtDefaultLevel(golang)})
		if err != nil {
			t.Fatalf("NewGoal: %v", err)
		}
		p := mustWithSkill(t, profile.New("learner-1"), profile.Skill{ID: docker, Level: 2, Years: 1.5})
		p, err = p.WithGoal(goal)
		if err != nil {
			t.Fatalf("WithGoal: %v", err)
		}
		p = mustMarkDone(t, p.WithOverrides(profile.Overrides{}.Add(docker)), docker, profile.LevelGuided)
		style := profile.WorkingStyle{LearnsBy: profile.LearnByBuilding, TestsFirst: true, Summary: "Learns by building, writes tests."}
		p, err = p.WithStyle(style)
		if err != nil {
			t.Fatalf("WithStyle: %v", err)
		}

		t.Run("when it is encoded to JSON and decoded again", func(t *testing.T) {
			t.Run("then it is valid and has the same content", func(t *testing.T) {
				// arrange
				data, err := json.Marshal(p)
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}

				// act
				var reopened profile.Profile
				err = json.Unmarshal(data, &reopened)

				// assert
				if err != nil {
					t.Fatalf("unmarshal: %v", err)
				}
				if err := reopened.Validate(); err != nil {
					t.Fatalf("Validate: %v", err)
				}
				if reopened.LevelOf(docker) != 2 || reopened.Goal.Targets[0].SkillID != golang || !reopened.Overrides.IsAdded(docker) || reopened.ReachedLevel(docker) != profile.LevelGuided || reopened.Style != style {
					t.Fatalf("reopened = %+v; want the saved content", reopened)
				}
			})
		})
	})

	t.Run("given a saved file that was edited by hand", func(t *testing.T) {
		cases := []struct {
			name string
			file string
			want error
		}{
			{name: "the same skill twice", file: `{"skills":[{"id":52,"level":1},{"id":52,"level":2}]}`, want: profile.ErrDuplicateSkill},
			{name: "a level above 5", file: `{"skills":[{"id":52,"level":7}]}`, want: profile.ErrLevelOutOfRange},
			{name: "an unknown goal kind", file: `{"goal":{"kind":"hobby","text":"Go"}}`, want: profile.ErrUnknownGoalKind},
			{name: "a style with an unknown learning mode", file: `{"style":{"learns_by":"dream","summary":"x"}}`, want: profile.ErrInvalidStyle},
		}
		for _, tc := range cases {
			t.Run("when it holds "+tc.name, func(t *testing.T) {
				t.Run("then Validate rejects it", func(t *testing.T) {
					// arrange
					var reopened profile.Profile
					if err := json.Unmarshal([]byte(tc.file), &reopened); err != nil {
						t.Fatalf("unmarshal: %v", err)
					}

					// act
					err := reopened.Validate()

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("Validate error = %v; want %v", err, tc.want)
					}
				})
			})
		}
	})

	t.Run("given a new profile with no goal yet", func(t *testing.T) {
		t.Run("when it is validated", func(t *testing.T) {
			t.Run("then it is valid", func(t *testing.T) {
				// arrange
				p := profile.New("learner-1")

				// act
				err := p.Validate()

				// assert
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
			})
		})
	})
}

func TestLearnerConfirmsTheirWorkingStyle(t *testing.T) {
	t.Run("given a profile with no working style", func(t *testing.T) {
		empty := profile.New("learner-1")

		t.Run("when the learner accepts a proposed style", func(t *testing.T) {
			t.Run("then the profile keeps it and the original stays empty", func(t *testing.T) {
				// arrange
				style := profile.WorkingStyle{LearnsBy: profile.LearnByExample, SmallSteps: true, Summary: "Learns by changing existing code."}

				// act
				p, err := empty.WithStyle(style)

				// assert
				if err != nil {
					t.Fatalf("WithStyle: %v", err)
				}
				if p.Style != style || !empty.Style.IsZero() {
					t.Fatalf("style = %+v, original = %+v; want the accepted style on the copy only", p.Style, empty.Style)
				}
			})
		})

		t.Run("when the style has no summary", func(t *testing.T) {
			t.Run("then it is refused", func(t *testing.T) {
				// arrange
				style := profile.WorkingStyle{LearnsBy: profile.LearnByReading, Summary: "  "}

				// act
				_, err := empty.WithStyle(style)

				// assert
				if !errors.Is(err, profile.ErrInvalidStyle) {
					t.Fatalf("WithStyle error = %v; want ErrInvalidStyle", err)
				}
			})
		})
	})
}

func TestLearnerRatesSkillsOnOneScale(t *testing.T) {
	t.Run("given the shared level scale", func(t *testing.T) {
		want := []string{
			"0 None – never used it",
			"1 Aware – tutorials or reading",
			"2 Guided – built small things with help",
			"3 Independent – shipped a feature alone",
			"4 Proficient – production experience, designs and reviews",
			"5 Expert – teaches it, knows the internals",
		}

		t.Run("when every level is described", func(t *testing.T) {
			t.Run("then each level has its one-line meaning in order", func(t *testing.T) {
				// arrange
				scale := profile.Scale()

				// act
				var got []string
				for _, level := range scale {
					got = append(got, level.Describe())
				}

				// assert
				if !slices.Equal(got, want) {
					t.Fatalf("scale = %q; want %q", got, want)
				}
			})
		})
	})
}

func skillID(t *testing.T, name string) skills.ID {
	t.Helper()
	graph, err := skills.Load()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	s, ok := graph.FindByName(name)
	if !ok {
		t.Fatalf("skill %q not in catalog", name)
	}
	return s.ID
}

func mustWithSkill(t *testing.T, p profile.Profile, s profile.Skill) profile.Profile {
	t.Helper()
	next, err := p.WithSkill(s)
	if err != nil {
		t.Fatalf("WithSkill(%+v): %v", s, err)
	}
	return next
}

func mustMarkDone(t *testing.T, p profile.Profile, id skills.ID, reached profile.Level) profile.Profile {
	t.Helper()
	next, err := p.MarkDone(id, reached)
	if err != nil {
		t.Fatalf("mark %d done: %v", id, err)
	}
	return next
}
