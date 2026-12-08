package path_test

import (
	"slices"
	"testing"

	"github.com/diegolanda/learnpath/internal/gap"
	"github.com/diegolanda/learnpath/internal/path"
	"github.com/diegolanda/learnpath/internal/skills"
)

func TestLearnerFollowsPath(t *testing.T) {
	t.Run("given a goal of Next.js then Docker, and FastAPI added by the learner", func(t *testing.T) {
		graph := loadCatalog(t)
		javascript := find(t, graph, "JavaScript")
		node := find(t, graph, "Node.js")
		next := find(t, graph, "Next.js")
		docker := find(t, graph, "Docker")
		python := find(t, graph, "Python")
		fastapi := find(t, graph, "FastAPI")
		items := []gap.Item{
			{SkillID: javascript, Current: 1, Required: 2, Reason: gap.ReasonPrerequisite},
			{SkillID: node, Current: 0, Required: 2, Reason: gap.ReasonPrerequisite},
			{SkillID: next, Current: 0, Required: 3, Reason: gap.ReasonTarget},
			{SkillID: docker, Current: 0, Required: 3, Reason: gap.ReasonTarget},
			{SkillID: python, Current: 0, Required: 2, Reason: gap.ReasonPrerequisite},
			{SkillID: fastapi, Current: 0, Required: 3, Reason: gap.ReasonAdded},
		}
		priority := []skills.ID{next, docker, fastapi}

		t.Run("when the path is built", func(t *testing.T) {
			t.Run("then each target follows its ancestors, in goal order, with added skills last", func(t *testing.T) {
				// arrange
				gapItems := slices.Clone(items)

				// act
				p := path.Build(graph, gapItems, priority)

				// assert
				want := []skills.ID{javascript, node, next, docker, python, fastapi}
				if got := stepIDs(p); !slices.Equal(got, want) {
					t.Fatalf("order = %v; want %v", got, want)
				}
			})

			t.Run("then each step costs the levels to gain times the hours for its depth", func(t *testing.T) {
				// arrange
				gapItems := slices.Clone(items)

				// act
				p := path.Build(graph, gapItems, priority)

				// assert
				var hours []int
				for _, s := range p.Steps {
					hours = append(hours, s.Hours)
				}
				want := []int{1 * 20, 2 * 12, 3 * 8, 3 * 20, 2 * 20, 3 * 12}
				if !slices.Equal(hours, want) || p.Hours() != 20+24+24+60+40+36 {
					t.Fatalf("hours = %v, total %d; want %v, total %d", hours, p.Hours(), want, 204)
				}
			})
		})

		t.Run("when the learner has finished JavaScript", func(t *testing.T) {
			t.Run("then Node.js is next", func(t *testing.T) {
				// arrange
				p := path.Build(graph, items, priority)

				// act
				progress := path.Summarize(p, path.Done{javascript: 2})

				// assert
				if !progress.HasNext || progress.Next.SkillID != node {
					t.Fatalf("next = %v (has next %v); want Node.js %d", progress.Next.SkillID, progress.HasNext, node)
				}
				if progress.HoursDone != 20 || progress.HoursLeft != 184 {
					t.Fatalf("hours done %d, left %d; want 20 and 184", progress.HoursDone, progress.HoursLeft)
				}
			})
		})

		t.Run("when the learner marks Node.js done before JavaScript", func(t *testing.T) {
			t.Run("then JavaScript is next, because Next.js still waits for it", func(t *testing.T) {
				// arrange
				p := path.Build(graph, items, priority)

				// act
				progress := path.Summarize(p, path.Done{node: 2})

				// assert
				if !progress.HasNext || progress.Next.SkillID != javascript {
					t.Fatalf("next = %v (has next %v); want JavaScript %d", progress.Next.SkillID, progress.HasNext, javascript)
				}
			})
		})

		t.Run("when the learner removed Node.js from the gap", func(t *testing.T) {
			t.Run("then Next.js waits only for JavaScript", func(t *testing.T) {
				// arrange
				withoutNode := slices.DeleteFunc(slices.Clone(items), func(i gap.Item) bool { return i.SkillID == node })
				p := path.Build(graph, withoutNode, priority)

				// act
				progress := path.Summarize(p, path.Done{javascript: 2})

				// assert
				if !progress.HasNext || progress.Next.SkillID != next {
					t.Fatalf("next = %v (has next %v); want Next.js %d", progress.Next.SkillID, progress.HasNext, next)
				}
			})
		})

		t.Run("when every step is done", func(t *testing.T) {
			t.Run("then there is no next step and no hours left", func(t *testing.T) {
				// arrange
				p := path.Build(graph, items, priority)

				// act
				progress := path.Summarize(p, allDone(p))

				// assert
				if progress.HasNext || progress.HoursLeft != 0 || len(progress.Remaining) != 0 {
					t.Fatalf("progress = %+v; want complete", progress)
				}
			})
		})
	})
}

func TestLearnerSwitchesGoalMidPath(t *testing.T) {
	t.Run("given a learner on a Next.js and PostgreSQL path with JavaScript and SQL done", func(t *testing.T) {
		graph := loadCatalog(t)
		javascript := find(t, graph, "JavaScript")
		node := find(t, graph, "Node.js")
		next := find(t, graph, "Next.js")
		sql := find(t, graph, "SQL")
		postgres := find(t, graph, "PostgreSQL")
		python := find(t, graph, "Python")
		fastapi := find(t, graph, "FastAPI")
		before := path.Build(graph, []gap.Item{
			{SkillID: javascript, Current: 0, Required: 2, Reason: gap.ReasonPrerequisite},
			{SkillID: node, Current: 0, Required: 2, Reason: gap.ReasonPrerequisite},
			{SkillID: next, Current: 0, Required: 3, Reason: gap.ReasonTarget},
			{SkillID: sql, Current: 0, Required: 2, Reason: gap.ReasonPrerequisite},
			{SkillID: postgres, Current: 0, Required: 3, Reason: gap.ReasonTarget},
		}, []skills.ID{next, postgres})
		done := path.Done{javascript: 2, sql: 2}

		t.Run("when the goal changes to FastAPI and PostgreSQL", func(t *testing.T) {
			after := path.Build(graph, []gap.Item{
				{SkillID: python, Current: 0, Required: 2, Reason: gap.ReasonPrerequisite},
				{SkillID: fastapi, Current: 0, Required: 3, Reason: gap.ReasonTarget},
				{SkillID: sql, Current: 0, Required: 2, Reason: gap.ReasonPrerequisite},
				{SkillID: postgres, Current: 0, Required: 3, Reason: gap.ReasonTarget},
			}, []skills.ID{fastapi, postgres})

			t.Run("then the diff lists kept, added and dropped steps", func(t *testing.T) {
				// arrange
				from, to := before, after

				// act
				diff := path.Compare(from, to, done)

				// assert
				if !slices.Equal(diff.Kept, []skills.ID{sql, postgres}) {
					t.Fatalf("kept = %v; want SQL, PostgreSQL", diff.Kept)
				}
				if !slices.Equal(diff.Added, []skills.ID{python, fastapi}) {
					t.Fatalf("added = %v; want Python, FastAPI", diff.Added)
				}
				if !slices.Equal(diff.Dropped, []skills.ID{javascript, node, next}) {
					t.Fatalf("dropped = %v; want JavaScript, Node.js, Next.js", diff.Dropped)
				}
			})

			t.Run("then finished SQL carries over and finished JavaScript is no longer used", func(t *testing.T) {
				// arrange
				from, to := before, after

				// act
				diff := path.Compare(from, to, done)

				// assert
				if !slices.Equal(diff.DoneCarried, []skills.ID{sql}) || !slices.Equal(diff.DoneUnused, []skills.ID{javascript}) {
					t.Fatalf("done carried = %v, unused = %v; want [SQL], [JavaScript]", diff.DoneCarried, diff.DoneUnused)
				}
			})

			t.Run("then the hours left before and after the switch are shown", func(t *testing.T) {
				// arrange
				from, to := before, after

				// act
				diff := path.Compare(from, to, done)

				// assert
				if diff.HoursBefore != 24+24+36 || diff.HoursAfter != 40+36+36 {
					t.Fatalf("hours before %d, after %d; want 84 and 112", diff.HoursBefore, diff.HoursAfter)
				}
			})
		})
	})
}

func TestLearnerSwitchesToAGoalThatNeedsMore(t *testing.T) {
	t.Run("given a learner who finished Docker at level 2 as an added skill", func(t *testing.T) {
		graph := loadCatalog(t)
		docker := find(t, graph, "Docker")
		before := path.Build(graph, []gap.Item{{SkillID: docker, Current: 0, Required: 2, Reason: gap.ReasonAdded}}, []skills.ID{docker})
		done := path.Done{docker: 2}

		t.Run("when the new goal needs Docker at level 3", func(t *testing.T) {
			after := path.Build(graph, []gap.Item{{SkillID: docker, Current: 0, Required: 3, Reason: gap.ReasonTarget}}, []skills.ID{docker})

			t.Run("then Docker is partly carried, not done", func(t *testing.T) {
				// arrange
				from, to := before, after

				// act
				diff := path.Compare(from, to, done)

				// assert
				if !slices.Equal(diff.PartlyCarried, []skills.ID{docker}) || len(diff.DoneCarried) != 0 {
					t.Fatalf("partly carried = %v, done carried = %v; want [Docker], []", diff.PartlyCarried, diff.DoneCarried)
				}
				if diff.HoursBefore != 0 || diff.HoursAfter != 20 {
					t.Fatalf("hours before %d, after %d; want 0 and 20", diff.HoursBefore, diff.HoursAfter)
				}
			})

			t.Run("then Docker remains from level 2 with one level and its hours left", func(t *testing.T) {
				// arrange
				p := after

				// act
				progress := path.Summarize(p, done)

				// assert
				if !progress.HasNext || progress.Next.SkillID != docker || progress.Next.Current != 2 || progress.Next.Hours != 20 {
					t.Fatalf("next = %+v; want Docker from level 2 with 20 hours", progress.Next)
				}
				if progress.HoursLeft != 20 || progress.HoursDone != 40 {
					t.Fatalf("hours left %d, done %d; want 20 and 40", progress.HoursLeft, progress.HoursDone)
				}
			})
		})
	})
}

func allDone(p path.Path) path.Done {
	done := path.Done{}
	for _, s := range p.Steps {
		done[s.SkillID] = s.Required
	}
	return done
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

func stepIDs(p path.Path) []skills.ID {
	ids := make([]skills.ID, 0, len(p.Steps))
	for _, s := range p.Steps {
		ids = append(ids, s.SkillID)
	}
	return ids
}
