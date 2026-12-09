package app_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

const (
	backendGoal = "Backend engineer in Go building APIs"
	pythonGoal  = "Python developer building REST APIs"
)

func backendAgent(c catalog) *fakeAgent {
	return &fakeAgent{goals: map[string]app.GoalProposal{
		backendGoal: proposal(
			profile.TargetAtDefaultLevel(c.id("Golang")),
			profile.TargetAtDefaultLevel(c.id("REST API")),
		),
	}}
}

func withBackendGoal(t *testing.T, c catalog, agent *fakeAgent) *app.Service {
	t.Helper()
	svc, _ := newService(c, agent)
	if _, err := svc.SetGoal(context.Background(), learnerID, profile.GoalRole, backendGoal); err != nil {
		t.Fatalf("set goal: %v", err)
	}
	return svc
}

func TestLearnerEntersSkillsByHand(t *testing.T) {
	t.Run("given a learner with an empty profile", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()
		typescript := c.id("TypeScript")

		t.Run("when they set TypeScript at level 4 with 6 years", func(t *testing.T) {
			t.Run("then the profile keeps the skill", func(t *testing.T) {
				// arrange
				svc, _ := newService(c, &fakeAgent{})
				skill := profile.Skill{ID: typescript, Level: profile.LevelProficient, Years: 6}

				// act
				_, err := svc.SetSkill(ctx, learnerID, skill)

				// assert
				if err != nil {
					t.Fatalf("set skill: %v", err)
				}
				saved := mustProfile(t, svc)
				if !slices.Equal(saved.Skills, []profile.Skill{skill}) {
					t.Fatalf("skills = %v; want %v", saved.Skills, []profile.Skill{skill})
				}
			})
		})

		t.Run("when they set the level back to none", func(t *testing.T) {
			t.Run("then the skill leaves the profile", func(t *testing.T) {
				// arrange
				svc, _ := newService(c, &fakeAgent{})
				if _, err := svc.SetSkill(ctx, learnerID, profile.Skill{ID: typescript, Level: profile.LevelGuided}); err != nil {
					t.Fatalf("set skill: %v", err)
				}

				// act
				p, err := svc.SetSkill(ctx, learnerID, profile.Skill{ID: typescript, Level: profile.LevelNone})

				// assert
				if err != nil {
					t.Fatalf("clear skill: %v", err)
				}
				if len(p.Skills) != 0 {
					t.Fatalf("skills = %v; want none", p.Skills)
				}
			})
		})

		t.Run("when they send a skill id that is not in the catalog", func(t *testing.T) {
			t.Run("then the change is rejected and nothing is saved", func(t *testing.T) {
				// arrange
				svc, store := newService(c, &fakeAgent{})
				skill := profile.Skill{ID: c.unknownID(), Level: profile.LevelGuided}

				// act
				_, err := svc.SetSkill(ctx, learnerID, skill)

				// assert
				if !errors.Is(err, app.ErrUnknownSkill) {
					t.Fatalf("err = %v; want ErrUnknownSkill", err)
				}
				if _, loadErr := store.Load(ctx, learnerID); !errors.Is(loadErr, app.ErrProfileNotFound) {
					t.Fatalf("a profile was saved after a rejected change")
				}
			})
		})
	})
}

func TestLearnerSetsAGoal(t *testing.T) {
	t.Run("given a learner and an agent that resolves the backend goal", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()

		t.Run("when they set the goal", func(t *testing.T) {
			t.Run("then the targets are saved and the gap includes their prerequisites", func(t *testing.T) {
				// arrange
				svc, _ := newService(c, backendAgent(c))

				// act
				set, err := svc.SetGoal(ctx, learnerID, profile.GoalRole, backendGoal)

				// assert
				if err != nil {
					t.Fatalf("set goal: %v", err)
				}
				if len(set.Profile.Goal.Targets) != 2 {
					t.Fatalf("targets = %v; want Golang and REST API", set.Profile.Goal.Targets)
				}
				items := mustGap(t, svc)
				if !slices.ContainsFunc(items, func(i gap.Item) bool { return i.SkillID == c.id("API") }) {
					t.Fatalf("gap = %v; want the API prerequisite", items)
				}
			})
		})

		t.Run("when they set the same goal twice", func(t *testing.T) {
			t.Run("then the agent is asked only once", func(t *testing.T) {
				// arrange
				agent := backendAgent(c)
				svc := withBackendGoal(t, c, agent)

				// act
				_, err := svc.SetGoal(ctx, learnerID, profile.GoalRole, backendGoal)

				// assert
				if err != nil {
					t.Fatalf("set goal: %v", err)
				}
				if goals, _, _ := agent.calls(); goals != 1 {
					t.Fatalf("agent calls = %d; want 1", goals)
				}
			})
		})

		t.Run("when the agent answer is degraded and they set the goal again", func(t *testing.T) {
			t.Run("then the agent is asked again", func(t *testing.T) {
				// arrange
				agent := backendAgent(c)
				degraded := agent.goals[backendGoal]
				degraded.Degraded = true
				agent.goals[backendGoal] = degraded
				svc := withBackendGoal(t, c, agent)

				// act
				_, err := svc.SetGoal(ctx, learnerID, profile.GoalRole, backendGoal)

				// assert
				if err != nil {
					t.Fatalf("set goal: %v", err)
				}
				if goals, _, _ := agent.calls(); goals != 2 {
					t.Fatalf("agent calls = %d; want 2", goals)
				}
			})
		})

		t.Run("when the agent proposes a target that is not in the catalog", func(t *testing.T) {
			t.Run("then the goal is rejected and not saved", func(t *testing.T) {
				// arrange
				agent := &fakeAgent{goals: map[string]app.GoalProposal{
					backendGoal: proposal(profile.TargetAtDefaultLevel(c.unknownID())),
				}}
				svc, store := newService(c, agent)

				// act
				_, err := svc.SetGoal(ctx, learnerID, profile.GoalRole, backendGoal)

				// assert
				if !errors.Is(err, app.ErrUnknownSkill) {
					t.Fatalf("err = %v; want ErrUnknownSkill", err)
				}
				if _, loadErr := store.Load(ctx, learnerID); !errors.Is(loadErr, app.ErrProfileNotFound) {
					t.Fatalf("a goal was saved after a rejected proposal")
				}
			})
		})
	})
}

func TestLearnerEditsTheGap(t *testing.T) {
	t.Run("given a learner with the backend goal", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()

		t.Run("when they remove the API prerequisite and add Redis", func(t *testing.T) {
			t.Run("then API stays out and Redis appears on recompute", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))
				if _, err := svc.RemoveSkill(ctx, learnerID, c.id("API")); err != nil {
					t.Fatalf("remove: %v", err)
				}

				// act
				_, err := svc.AddSkill(ctx, learnerID, c.id("Redis"))

				// assert
				if err != nil {
					t.Fatalf("add: %v", err)
				}
				items := mustGap(t, svc)
				has := func(id skills.ID) bool {
					return slices.ContainsFunc(items, func(i gap.Item) bool { return i.SkillID == id })
				}
				if has(c.id("API")) || !has(c.id("Redis")) {
					t.Fatalf("gap = %v; want Redis and no API", items)
				}
			})
		})

		t.Run("when they remove API and then restore it", func(t *testing.T) {
			t.Run("then API is back as a prerequisite, not as a skill they added", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))
				api := c.id("API")
				if _, err := svc.RemoveSkill(ctx, learnerID, api); err != nil {
					t.Fatalf("remove: %v", err)
				}

				// act
				p, err := svc.RestoreSkill(ctx, learnerID, api)

				// assert
				if err != nil {
					t.Fatalf("restore: %v", err)
				}
				items := mustGap(t, svc)
				i := slices.IndexFunc(items, func(i gap.Item) bool { return i.SkillID == api })
				if i < 0 || items[i].Reason != gap.ReasonPrerequisite || p.Overrides.IsAdded(api) {
					t.Fatalf("gap = %v, overrides %+v; want API back as a prerequisite only", items, p.Overrides)
				}
			})
		})

		t.Run("when they add a skill id that is not in the catalog", func(t *testing.T) {
			t.Run("then the change is rejected", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))

				// act
				_, err := svc.AddSkill(ctx, learnerID, c.unknownID())

				// assert
				if !errors.Is(err, app.ErrUnknownSkill) {
					t.Fatalf("err = %v; want ErrUnknownSkill", err)
				}
			})
		})
	})
}

func TestLearnerWorksThroughThePath(t *testing.T) {
	t.Run("given a learner with the backend goal", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()

		t.Run("when they open the path", func(t *testing.T) {
			t.Run("then API comes before REST API", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))

				// act
				plan, err := svc.Path(ctx, learnerID)

				// assert
				if err != nil {
					t.Fatalf("path: %v", err)
				}
				ids := stepIDs(plan.Path.Steps)
				if slices.Index(ids, c.id("API")) > slices.Index(ids, c.id("REST API")) {
					t.Fatalf("steps = %v; API must come before REST API", ids)
				}
			})
		})

		t.Run("when they mark API done", func(t *testing.T) {
			t.Run("then the step's target level is recorded and API counts as done", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))
				api := c.id("API")

				// act
				p, err := svc.MarkDone(ctx, learnerID, api)

				// assert
				if err != nil {
					t.Fatalf("mark done: %v", err)
				}
				if p.ReachedLevel(api) != profile.PrerequisiteLevel {
					t.Fatalf("reached = %d; want %d", p.ReachedLevel(api), profile.PrerequisiteLevel)
				}
				plan := mustPath(t, svc)
				if !slices.Contains(stepIDs(plan.Progress.Done), api) {
					t.Fatalf("done steps = %v; want API", stepIDs(plan.Progress.Done))
				}
			})
		})

		t.Run("when they mark a step done that an earlier goal already took higher", func(t *testing.T) {
			t.Run("then the higher level is kept", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))
				restAPI := c.id("REST API")
				deeper := profile.Goal{Kind: profile.GoalRole, Text: backendGoal, Targets: []profile.Target{{SkillID: restAPI, Level: profile.LevelProficient}}}
				if _, err := svc.ApplyGoalChange(ctx, learnerID, deeper); err != nil {
					t.Fatalf("apply deeper goal: %v", err)
				}
				if _, err := svc.MarkDone(ctx, learnerID, restAPI); err != nil {
					t.Fatalf("mark done at level 4: %v", err)
				}
				if _, err := svc.SetGoal(ctx, learnerID, profile.GoalRole, backendGoal); err != nil {
					t.Fatalf("back to level 3 goal: %v", err)
				}

				// act
				p, err := svc.MarkDone(ctx, learnerID, restAPI)

				// assert
				if err != nil {
					t.Fatalf("mark done: %v", err)
				}
				if p.ReachedLevel(restAPI) != profile.LevelProficient {
					t.Fatalf("reached = %d; want %d", p.ReachedLevel(restAPI), profile.LevelProficient)
				}
			})
		})

		t.Run("when they undo a done step", func(t *testing.T) {
			t.Run("then the step is open again", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))
				api := c.id("API")
				if _, err := svc.MarkDone(ctx, learnerID, api); err != nil {
					t.Fatalf("mark done: %v", err)
				}

				// act
				_, err := svc.UnmarkDone(ctx, learnerID, api)

				// assert
				if err != nil {
					t.Fatalf("unmark: %v", err)
				}
				if slices.Contains(stepIDs(mustPath(t, svc).Progress.Done), api) {
					t.Fatalf("API is still done after undo")
				}
			})
		})

		t.Run("when they mark a catalog skill that is not on the path", func(t *testing.T) {
			t.Run("then the change is rejected", func(t *testing.T) {
				// arrange
				svc := withBackendGoal(t, c, backendAgent(c))

				// act
				_, err := svc.MarkDone(ctx, learnerID, c.id("Python"))

				// assert
				if !errors.Is(err, app.ErrNotInPath) {
					t.Fatalf("err = %v; want ErrNotInPath", err)
				}
			})
		})
	})
}

func TestLearnerAsksTheAgentAboutAStep(t *testing.T) {
	t.Run("given a learner with the backend goal", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()
		restAPI := c.id("REST API")

		t.Run("when they open the REST API brief twice", func(t *testing.T) {
			t.Run("then the agent writes it once for that step", func(t *testing.T) {
				// arrange
				agent := backendAgent(c)
				agent.brief = app.Brief{Practice: "Build a bookmarks API", Outcome: app.Outcome{Source: "fake"}}
				svc := withBackendGoal(t, c, agent)
				if _, err := svc.StepBrief(ctx, learnerID, restAPI); err != nil {
					t.Fatalf("first brief: %v", err)
				}

				// act
				brief, err := svc.StepBrief(ctx, learnerID, restAPI)

				// assert
				if err != nil {
					t.Fatalf("brief: %v", err)
				}
				if _, briefs, _ := agent.calls(); brief.Practice != "Build a bookmarks API" || briefs != 1 {
					t.Fatalf("brief = %+v after %d calls; want the agent brief from one call", brief, briefs)
				}
				if agent.briefSteps[0].SkillID != restAPI {
					t.Fatalf("brief step = %d; want REST API", agent.briefSteps[0].SkillID)
				}
			})
		})

		t.Run("when the goal changes and they open the REST API brief again", func(t *testing.T) {
			t.Run("then the agent writes a new brief", func(t *testing.T) {
				// arrange
				agent := backendAgent(c)
				agent.goals[pythonGoal] = proposal(profile.TargetAtDefaultLevel(c.id("Python")), profile.TargetAtDefaultLevel(restAPI))
				svc := withBackendGoal(t, c, agent)
				if _, err := svc.StepBrief(ctx, learnerID, restAPI); err != nil {
					t.Fatalf("first brief: %v", err)
				}
				if _, err := svc.SetGoal(ctx, learnerID, profile.GoalRole, pythonGoal); err != nil {
					t.Fatalf("change goal: %v", err)
				}

				// act
				_, err := svc.StepBrief(ctx, learnerID, restAPI)

				// assert
				if err != nil {
					t.Fatalf("brief: %v", err)
				}
				if _, briefs, _ := agent.calls(); briefs != 2 {
					t.Fatalf("brief calls = %d; want 2", briefs)
				}
			})
		})

		t.Run("when they ask for a brief they cannot use", func(t *testing.T) {
			cases := []struct {
				name  string
				skill func(t *testing.T, svc *app.Service) skills.ID
				want  error
			}{
				{"then a step that is already done is refused", func(t *testing.T, svc *app.Service) skills.ID {
					if _, err := svc.MarkDone(ctx, learnerID, c.id("API")); err != nil {
						t.Fatalf("mark done: %v", err)
					}
					return c.id("API")
				}, app.ErrStepDone},
				{"then a skill that is not on the path is refused", func(*testing.T, *app.Service) skills.ID { return c.id("Python") }, app.ErrNotInPath},
				{"then a skill that is not in the catalog is refused", func(*testing.T, *app.Service) skills.ID { return c.unknownID() }, app.ErrUnknownSkill},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					// arrange
					svc := withBackendGoal(t, c, backendAgent(c))
					skill := tc.skill(t, svc)

					// act
					_, err := svc.StepBrief(ctx, learnerID, skill)

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("err = %v; want %v", err, tc.want)
					}
				})
			}
		})

		t.Run("when the fallback answers the check but says done", func(t *testing.T) {
			t.Run("then the step is not marked done", func(t *testing.T) {
				// arrange
				agent := backendAgent(c)
				agent.check = app.DoneCheck{Done: true, Outcome: app.Outcome{Source: "fallback", Degraded: true}}
				svc := withBackendGoal(t, c, agent)

				// act
				result, err := svc.CheckDone(ctx, learnerID, restAPI, "Built a bookmarks API")

				// assert
				if err != nil {
					t.Fatalf("check: %v", err)
				}
				if result.Marked || mustProfile(t, svc).ReachedLevel(restAPI) != profile.LevelNone {
					t.Fatalf("result = %+v; a degraded check must not mark the step", result)
				}
			})
		})

		t.Run("when the agent says their evidence shows the step is done", func(t *testing.T) {
			t.Run("then the step is marked done", func(t *testing.T) {
				// arrange
				agent := backendAgent(c)
				agent.check = app.DoneCheck{Done: true, Outcome: app.Outcome{Source: "fake"}}
				svc := withBackendGoal(t, c, agent)

				// act
				result, err := svc.CheckDone(ctx, learnerID, restAPI, "Built a bookmarks API with tests")

				// assert
				if err != nil {
					t.Fatalf("check: %v", err)
				}
				if !result.Marked || result.Profile.ReachedLevel(restAPI) != profile.DefaultTargetLevel {
					t.Fatalf("result = %+v; want REST API marked at level %d", result, profile.DefaultTargetLevel)
				}
			})
		})

		t.Run("when the agent says the step is not done yet", func(t *testing.T) {
			t.Run("then the step stays open and the verdict comes back", func(t *testing.T) {
				// arrange
				agent := backendAgent(c)
				agent.check = app.DoneCheck{Reason: "errors are plain text", Missing: []string{"JSON errors"}}
				svc := withBackendGoal(t, c, agent)

				// act
				result, err := svc.CheckDone(ctx, learnerID, restAPI, "Built a bookmarks API")

				// assert
				if err != nil {
					t.Fatalf("check: %v", err)
				}
				if result.Marked || result.Check.Reason != "errors are plain text" {
					t.Fatalf("result = %+v; want the verdict and no mark", result)
				}
			})
		})
	})
}

func TestLearnerSwitchesGoalMidPath(t *testing.T) {
	t.Run("given a learner on the backend path who finished API", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()
		start := func(t *testing.T) *app.Service {
			agent := backendAgent(c)
			agent.goals[pythonGoal] = proposal(
				profile.TargetAtDefaultLevel(c.id("Python")),
				profile.TargetAtDefaultLevel(c.id("REST API")),
			)
			svc := withBackendGoal(t, c, agent)
			if _, err := svc.MarkDone(ctx, learnerID, c.id("API")); err != nil {
				t.Fatalf("mark done: %v", err)
			}
			return svc
		}

		t.Run("when they preview a new goal", func(t *testing.T) {
			t.Run("then the diff shows what is kept, added, dropped and carried, and nothing is saved", func(t *testing.T) {
				// arrange
				svc := start(t)

				// act
				change, err := svc.PreviewGoalChange(ctx, learnerID, profile.GoalRole, pythonGoal)

				// assert
				if err != nil {
					t.Fatalf("preview: %v", err)
				}
				d := change.Diff
				if !slices.Contains(d.Added, c.id("Python")) || !slices.Contains(d.Dropped, c.id("Golang")) ||
					!slices.Contains(d.Kept, c.id("REST API")) || !slices.Contains(d.DoneCarried, c.id("API")) {
					t.Fatalf("diff = %+v", d)
				}
				saved := mustProfile(t, svc)
				if saved.Goal.Text != backendGoal {
					t.Fatalf("goal = %q; the preview must not save", saved.Goal.Text)
				}
			})
		})

		t.Run("when they apply the previewed goal", func(t *testing.T) {
			t.Run("then the new goal is saved and API stays done", func(t *testing.T) {
				// arrange
				svc := start(t)
				change, err := svc.PreviewGoalChange(ctx, learnerID, profile.GoalRole, pythonGoal)
				if err != nil {
					t.Fatalf("preview: %v", err)
				}

				// act
				p, err := svc.ApplyGoalChange(ctx, learnerID, change.Goal)

				// assert
				if err != nil {
					t.Fatalf("apply: %v", err)
				}
				if p.Goal.Text != pythonGoal || p.ReachedLevel(c.id("API")) != profile.PrerequisiteLevel {
					t.Fatalf("profile = %+v; want the new goal with API still done", p)
				}
			})
		})

		t.Run("when they apply a goal with a target that is not in the catalog", func(t *testing.T) {
			t.Run("then the change is rejected", func(t *testing.T) {
				// arrange
				svc := start(t)
				goal := profile.Goal{Kind: profile.GoalRole, Text: pythonGoal, Targets: []profile.Target{profile.TargetAtDefaultLevel(c.unknownID())}}

				// act
				_, err := svc.ApplyGoalChange(ctx, learnerID, goal)

				// assert
				if !errors.Is(err, app.ErrUnknownSkill) {
					t.Fatalf("err = %v; want ErrUnknownSkill", err)
				}
			})
		})
	})
}
