package gap_test

import (
	"slices"
	"testing"

	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

func TestLearnerSeesWhatIsMissing(t *testing.T) {
	t.Run("given a JavaScript developer who wants to learn Next.js", func(t *testing.T) {
		graph := loadCatalog(t)
		javascript := find(t, graph, "JavaScript")
		node := find(t, graph, "Node.js")
		next := find(t, graph, "Next.js")
		docker := find(t, graph, "Docker")
		learner := withGoal(t, withSkill(t, profile.New("learner-1"), javascript, profile.LevelProficient), next)

		t.Run("when the gap is analyzed", func(t *testing.T) {
			t.Run("then the skill the learner already knows drops out", func(t *testing.T) {
				// arrange
				p := learner

				// act
				items := gap.Analyze(graph, p)

				// assert
				if _, ok := itemFor(items, javascript); ok {
					t.Fatalf("gap = %v; JavaScript is known at level 4 and must not appear", items)
				}
			})

			t.Run("then the target and its missing ancestor appear at their required levels", func(t *testing.T) {
				// arrange
				p := learner

				// act
				items := gap.Analyze(graph, p)

				// assert
				want := []gap.Item{
					{SkillID: node, Current: profile.LevelNone, Required: profile.PrerequisiteLevel, Reason: gap.ReasonPrerequisite},
					{SkillID: next, Current: profile.LevelNone, Required: profile.DefaultTargetLevel, Reason: gap.ReasonTarget},
				}
				slices.SortFunc(want, func(a, b gap.Item) int { return int(a.SkillID - b.SkillID) })
				if !slices.Equal(items, want) {
					t.Fatalf("gap = %v; want %v", items, want)
				}
			})
		})

		t.Run("when the learner removes Node.js and the gap is analyzed again after a profile change", func(t *testing.T) {
			t.Run("then Node.js stays out of the gap", func(t *testing.T) {
				// arrange
				removed := learner.WithOverrides(learner.Overrides.Remove(node))
				changed := withSkill(t, removed, docker, profile.LevelAware)

				// act
				items := gap.Analyze(graph, changed)

				// assert
				if _, ok := itemFor(items, node); ok {
					t.Fatalf("gap = %v; removed Node.js came back", items)
				}
				if _, ok := itemFor(items, next); !ok {
					t.Fatalf("gap = %v; the Next.js target must stay", items)
				}
			})
		})

		t.Run("when the learner adds Docker and asks for the path priority", func(t *testing.T) {
			t.Run("then goal targets come first, followed by added skills", func(t *testing.T) {
				// arrange
				added := learner.WithOverrides(learner.Overrides.Add(docker))

				// act
				order := gap.Priority(added)

				// assert
				if want := []skills.ID{next, docker}; !slices.Equal(order, want) {
					t.Fatalf("priority = %v; want %v", order, want)
				}
			})
		})

		t.Run("when the learner removes the Next.js target and adds Docker", func(t *testing.T) {
			t.Run("then the path priority lists only Docker", func(t *testing.T) {
				// arrange
				changed := learner.WithOverrides(learner.Overrides.Remove(next).Add(docker))

				// act
				order := gap.Priority(changed)

				// assert
				if want := []skills.ID{docker}; !slices.Equal(order, want) {
					t.Fatalf("priority = %v; want %v", order, want)
				}
			})
		})

		t.Run("when the learner removes the Next.js target", func(t *testing.T) {
			t.Run("then Node.js, needed only by Next.js, leaves the gap too", func(t *testing.T) {
				// arrange
				removed := learner.WithOverrides(learner.Overrides.Remove(next))

				// act
				items := gap.Analyze(graph, removed)

				// assert
				if len(items) != 0 {
					t.Fatalf("gap = %v; want empty", items)
				}
			})
		})

		t.Run("when the learner adds JavaScript, which the goal already counts as known", func(t *testing.T) {
			t.Run("then JavaScript appears one level above the learner's level", func(t *testing.T) {
				// arrange
				added := learner.WithOverrides(learner.Overrides.Add(javascript))

				// act
				items := gap.Analyze(graph, added)

				// assert
				item, ok := itemFor(items, javascript)
				if !ok {
					t.Fatalf("gap = %v; added JavaScript is missing", items)
				}
				if item.Reason != gap.ReasonAdded || item.Required != profile.LevelExpert {
					t.Fatalf("JavaScript = %+v; want reason added, required level %d", item, profile.LevelExpert)
				}
			})
		})

		t.Run("when the learner adds Docker, which no target needs", func(t *testing.T) {
			t.Run("then Docker appears as an added skill at the default target level", func(t *testing.T) {
				// arrange
				added := learner.WithOverrides(learner.Overrides.Add(docker))

				// act
				items := gap.Analyze(graph, added)

				// assert
				item, ok := itemFor(items, docker)
				if !ok {
					t.Fatalf("gap = %v; added Docker is missing", items)
				}
				if item.Reason != gap.ReasonAdded || item.Required != profile.DefaultTargetLevel {
					t.Fatalf("Docker = %+v; want reason added, required level %d", item, profile.DefaultTargetLevel)
				}
			})
		})
	})
}

func loadCatalog(t *testing.T) *skills.Graph {
	t.Helper()
	graph, err := skills.Load()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	return graph
}

func find(t *testing.T, graph *skills.Graph, name string) skills.ID {
	t.Helper()
	s, ok := graph.FindByName(name)
	if !ok {
		t.Fatalf("skill %q not in catalog", name)
	}
	return s.ID
}

func withSkill(t *testing.T, p profile.Profile, id skills.ID, level profile.Level) profile.Profile {
	t.Helper()
	next, err := p.WithSkill(profile.Skill{ID: id, Level: level, Years: 1})
	if err != nil {
		t.Fatalf("add skill %d: %v", id, err)
	}
	return next
}

func withGoal(t *testing.T, p profile.Profile, targets ...skills.ID) profile.Profile {
	t.Helper()
	list := make([]profile.Target, 0, len(targets))
	for _, id := range targets {
		list = append(list, profile.TargetAtDefaultLevel(id))
	}
	goal, err := profile.NewGoal(profile.GoalStack, "learn the stack", list)
	if err != nil {
		t.Fatalf("new goal: %v", err)
	}
	next, err := p.WithGoal(goal)
	if err != nil {
		t.Fatalf("set goal: %v", err)
	}
	return next
}

func itemFor(items []gap.Item, id skills.ID) (gap.Item, bool) {
	for _, item := range items {
		if item.SkillID == id {
			return item, true
		}
	}
	return gap.Item{}, false
}
