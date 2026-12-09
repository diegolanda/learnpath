package agent_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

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

		t.Run("when the goal names skills in the plural", func(t *testing.T) {
			t.Run("then the fallback matches their singular catalog names", func(t *testing.T) {
				// arrange
				a := newAgent(graph, broken("claude"))
				want := []skills.ID{golang, find(t, graph, "API"), find(t, graph, "AWS")}

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalRole, "backend engineer in Go building APIs on AWS")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if !slices.Equal(targetIDs(got), want) {
					t.Fatalf("targets = %v; want Golang, API and AWS", targetIDs(got))
				}
			})
		})

		t.Run("when the goal uses plural English words that look like skill names", func(t *testing.T) {
			t.Run("then the fallback proposes no target", func(t *testing.T) {
				// arrange
				a := newAgent(graph, broken("claude"))

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalRole, "my career goes on while I fix shells, springs, lambdas and nodes at rests")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if len(got.Targets) != 0 {
					t.Fatalf("targets = %v; want none", targetIDs(got))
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

func TestAgentAnswersWithinItsTimeBudget(t *testing.T) {
	t.Run("given providers that hang or fail", func(t *testing.T) {
		graph := loadCatalog(t)
		const slack = 150 * time.Millisecond

		t.Run("when the goal is resolved", func(t *testing.T) {
			t.Run("then a provider gets only the time left in the budget", func(t *testing.T) {
				// arrange
				claude, codex := scripted("claude", reply{hang: true}), scripted("codex", reply{hang: true})
				budget := 250 * time.Millisecond
				a := newAgentWith(graph, agent.Config{Providers: []agent.Provider{claude, codex}, Timeout: time.Second, Budget: budget})
				start := time.Now()

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Docker")

				// assert
				elapsed := time.Since(start)
				if err != nil || elapsed > budget+slack {
					t.Fatalf("ResolveGoal err = %v after %s; want the fallback within %s", err, elapsed, budget)
				}
				if codex.calls() != 0 || !hasWarning(got.Outcome, "codex: skipped, the 250ms budget for this answer is used up") {
					t.Fatalf("codex calls = %d, warnings = %q; want codex skipped", codex.calls(), got.Warnings)
				}
			})
		})

		t.Run("when the goal is resolved a second time", func(t *testing.T) {
			t.Run("then both broken providers are skipped without a call", func(t *testing.T) {
				// arrange
				claude, codex := scripted("claude", reply{hang: true}, reply{hang: true}), broken("codex")
				a := newAgentWith(graph, agent.Config{Providers: []agent.Provider{claude, codex}, Timeout: 200 * time.Millisecond})
				if _, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Docker"); err != nil {
					t.Fatalf("first ResolveGoal: %v", err)
				}
				start := time.Now()

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Docker")

				// assert
				if err != nil || time.Since(start) > slack {
					t.Fatalf("second ResolveGoal err = %v after %s; want an immediate fallback", err, time.Since(start))
				}
				if claude.calls() != 1 || codex.calls() != 1 {
					t.Fatalf("calls: claude %d, codex %d; want 1 each", claude.calls(), codex.calls())
				}
				if !hasWarning(got.Outcome, "claude: skipped after a recent failure") || !hasWarning(got.Outcome, "codex: skipped after a recent failure") {
					t.Fatalf("warnings = %q; want both providers skipped", got.Warnings)
				}
			})
		})

		t.Run("when the budget cuts a healthy provider short", func(t *testing.T) {
			t.Run("then only the provider that used its full timeout is skipped next time", func(t *testing.T) {
				// arrange
				golang := find(t, graph, "Golang")
				claude := scripted("claude", reply{hang: true})
				codex := scripted("codex", reply{hang: true}, reply{out: goalJSON(golang)})
				a := newAgentWith(graph, agent.Config{Providers: []agent.Provider{claude, codex}, Timeout: 200 * time.Millisecond, Budget: 300 * time.Millisecond})
				first, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")
				if err != nil || !hasWarning(first.Outcome, "codex: provider timed out after") {
					t.Fatalf("first ResolveGoal = %+v, %v; want codex cut short by the budget", first.Outcome, err)
				}

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")

				// assert
				if err != nil || got.Source != "codex" || claude.calls() != 1 {
					t.Fatalf("second ResolveGoal = %+v, %v, claude calls %d; want claude skipped and codex to answer", got.Outcome, err, claude.calls())
				}
			})
		})

		t.Run("when the cooldown is over", func(t *testing.T) {
			t.Run("then the provider is tried again", func(t *testing.T) {
				// arrange
				golang := find(t, graph, "Golang")
				claude := scripted("claude", reply{err: agent.ErrFailed}, reply{out: goalJSON(golang)})
				cooldown := 100 * time.Millisecond
				a := newAgentWith(graph, agent.Config{Providers: []agent.Provider{claude}, Timeout: testTimeout, Cooldown: cooldown})
				if _, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go"); err != nil {
					t.Fatalf("first ResolveGoal: %v", err)
				}
				time.Sleep(cooldown + 50*time.Millisecond)

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")

				// assert
				if err != nil || got.Source != "claude" || claude.calls() != 2 {
					t.Fatalf("ResolveGoal = %+v, %v, claude calls %d; want claude to answer again", got.Outcome, err, claude.calls())
				}
			})
		})
	})

	t.Run("given a claude that gave invalid JSON twice", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Golang")

		t.Run("when the goal is resolved again", func(t *testing.T) {
			t.Run("then claude is not skipped, because it is reachable", func(t *testing.T) {
				// arrange
				claude := scripted("claude", reply{out: "no"}, reply{out: "still no"}, reply{out: goalJSON(golang)})
				a := newAgent(graph, claude)
				if _, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go"); err != nil {
					t.Fatalf("first ResolveGoal: %v", err)
				}

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Go")

				// assert
				if err != nil || got.Source != "claude" {
					t.Fatalf("ResolveGoal = %+v, %v; want claude to answer", got.Outcome, err)
				}
			})
		})
	})
}
