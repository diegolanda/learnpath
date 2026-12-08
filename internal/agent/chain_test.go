package agent_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/diegolanda/learnpath/internal/agent"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

func goalJSON(ids ...skills.ID) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, fmt.Sprintf(`{"skill_id":%d,"level":3,"reason":"core of the goal"}`, id))
	}
	return `{"targets":[` + strings.Join(parts, ",") + `]}`
}

func TestLearnerGetsAGoalWhenTheFirstProviderFails(t *testing.T) {
	t.Run("given claude fails and codex answers", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Golang")
		cases := []struct {
			name    string
			replies []reply
			warning string
		}{
			{"claude times out", []reply{{hang: true}}, "claude: provider timed out"},
			{"claude is not installed", []reply{{err: fmt.Errorf("%w: claude is not on PATH", agent.ErrUnavailable)}}, "claude: provider is not available"},
			{"claude exits with a non-zero code", []reply{{err: fmt.Errorf("%w: exit code 1", agent.ErrFailed)}}, "claude: provider failed: exit code 1"},
			{"claude returns empty output", []reply{{out: "  \n"}}, "claude: provider returned empty output"},
			{"claude returns invalid JSON twice", []reply{{out: "Sure! Here is the goal."}, {out: `{"targets":`}}, "claude: answer does not match the expected JSON"},
		}

		t.Run("when the goal is resolved", func(t *testing.T) {
			for _, c := range cases {
				t.Run("then codex answers after "+c.name, func(t *testing.T) {
					// arrange
					claude := scripted("claude", c.replies...)
					codex := scripted("codex", reply{out: goalJSON(golang)})
					a := newAgent(graph, claude, codex)

					// act
					got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")

					// assert
					if err != nil {
						t.Fatalf("ResolveGoal: %v", err)
					}
					if got.Source != "codex" || got.Degraded {
						t.Fatalf("source = %q, degraded = %v; want codex, not degraded", got.Source, got.Degraded)
					}
					if !hasWarning(got.Outcome, c.warning) {
						t.Fatalf("warnings = %q; want one containing %q", got.Warnings, c.warning)
					}
					if !slices.Equal(targetIDs(got), []skills.ID{golang}) {
						t.Fatalf("targets = %v; want Golang", targetIDs(got))
					}
				})
			}
		})
	})
}

func TestAgentRepairsAnInvalidAnswer(t *testing.T) {
	t.Run("given claude first answers with prose, then with valid JSON", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Golang")

		t.Run("when the goal is resolved", func(t *testing.T) {
			t.Run("then the repair prompt fixes the answer on the same provider", func(t *testing.T) {
				// arrange
				claude := scripted("claude", reply{out: "Golang, level 3."}, reply{out: "```json\n" + goalJSON(golang) + "\n```"})
				codex := scripted("codex")
				a := newAgent(graph, claude, codex)

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if got.Source != "claude" || len(got.Warnings) != 0 {
					t.Fatalf("outcome = %+v; want claude with no warnings", got.Outcome)
				}
				if claude.calls() != 2 || codex.calls() != 0 {
					t.Fatalf("calls: claude %d, codex %d; want 2 and 0", claude.calls(), codex.calls())
				}
				repair := claude.prompts[1]
				if !strings.HasPrefix(repair, claude.prompts[0]) || !strings.Contains(repair, "rejected") || !strings.Contains(repair, "Golang, level 3.") {
					t.Fatalf("repair prompt must repeat the task, quote the bad answer and say it was rejected:\n%s", repair)
				}
			})
		})
	})
}

func TestAgentDropsSkillsThatAreNotInTheCatalog(t *testing.T) {
	t.Run("given an LLM that invents skill ids", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Golang")
		invented := skills.ID(99999)

		t.Run("when some targets are invented", func(t *testing.T) {
			t.Run("then the known targets stay and a warning names the invented id", func(t *testing.T) {
				// arrange
				claude := scripted("claude", reply{out: goalJSON(invented, golang)})
				a := newAgent(graph, claude)

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if !slices.Equal(targetIDs(got), []skills.ID{golang}) {
					t.Fatalf("targets = %v; want only Golang", targetIDs(got))
				}
				if !hasWarning(got.Outcome, "dropped unknown skill id 99999") {
					t.Fatalf("warnings = %q; want the invented id named", got.Warnings)
				}
			})
		})

		t.Run("when every target is invented", func(t *testing.T) {
			t.Run("then the answer counts as invalid and the repair is tried", func(t *testing.T) {
				// arrange
				claude := scripted("claude", reply{out: goalJSON(invented)}, reply{out: goalJSON(golang)})
				a := newAgent(graph, claude)

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if claude.calls() != 2 || !slices.Equal(targetIDs(got), []skills.ID{golang}) {
					t.Fatalf("calls = %d, targets = %v; want a repair that gives Golang", claude.calls(), targetIDs(got))
				}
			})
		})

		t.Run("when a target level is outside the scale", func(t *testing.T) {
			t.Run("then that target is dropped with a warning", func(t *testing.T) {
				// arrange
				answer := fmt.Sprintf(`{"targets":[{"skill_id":%d,"level":9,"reason":"x"},{"skill_id":%d,"level":4,"reason":"y"}]}`, golang, find(t, graph, "Docker"))
				a := newAgent(graph, scripted("claude", reply{out: answer}))

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go and Docker")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if len(got.Targets) != 1 || got.Targets[0].Level != profile.LevelProficient || !hasWarning(got.Outcome, "dropped Golang") {
					t.Fatalf("got = %+v; want only Docker at level 4 and a warning for Golang", got)
				}
			})
		})
	})
}

func TestLearnerGetsAnAnswerWhenEveryProviderFails(t *testing.T) {
	t.Run("given claude and codex both fail", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Golang")
		docker := find(t, graph, "Docker")

		t.Run("when a goal that names skills is resolved", func(t *testing.T) {
			t.Run("then the fallback matches catalog names and marks the answer degraded", func(t *testing.T) {
				// arrange
				a := newAgent(graph, broken("claude"), broken("codex"))

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalRole, "Become a backend Go developer who ships with Docker.")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if got.Source != agent.SourceFallback || !got.Degraded {
					t.Fatalf("outcome = %+v; want a degraded fallback", got.Outcome)
				}
				if !hasWarning(got.Outcome, "claude: provider failed") || !hasWarning(got.Outcome, "codex: provider failed") {
					t.Fatalf("warnings = %q; want one per failed provider", got.Warnings)
				}
				if !slices.Equal(targetIDs(got), []skills.ID{golang, docker}) || got.Targets[0].Level != profile.DefaultTargetLevel {
					t.Fatalf("targets = %+v; want Golang then Docker at the default level", got.Targets)
				}
			})
		})

		t.Run("when the goal uses go only as an English verb", func(t *testing.T) {
			t.Run("then the fallback proposes no target and asks the learner to add them", func(t *testing.T) {
				// arrange
				a := newAgent(graph, broken("claude"))

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalRole, "I want to go further in my career")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if len(got.Targets) != 0 || !hasWarning(got.Outcome, "add target skills by hand") {
					t.Fatalf("got = %+v; want no targets and a warning", got)
				}
			})
		})
	})
}
