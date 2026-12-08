package evidence_test

import (
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

func TestLearnerBuildsProfileFromTwoSources(t *testing.T) {
	t.Run("given LinkedIn and GitHub evidence that overlap on Go", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		docker := find(t, graph, "Docker")
		typescript := find(t, graph, "TypeScript")
		items := []evidence.Item{
			{Source: evidence.SourceLinkedIn, SkillID: golang, Level: 2, Years: 4, Note: "listed in Skills.csv"},
			{Source: evidence.SourceGitHub, SkillID: golang, Level: 3, Years: 1, Note: "6 repos with go.mod"},
			{Source: evidence.SourceGitHub, SkillID: docker, Level: 2, Years: 1, Note: "Dockerfile in 3 repos"},
			{Source: evidence.SourceLinkedIn, SkillID: typescript, Level: 4, Years: 6},
		}

		t.Run("when the evidence is merged", func(t *testing.T) {
			t.Run("then each skill appears once, ordered by id", func(t *testing.T) {
				// arrange
				input := items

				// act
				proposal := evidence.Merge(graph, input)

				// assert
				var ids []skills.ID
				for _, s := range proposal.Suggestions {
					ids = append(ids, s.SkillID)
				}
				want := []skills.ID{golang, docker, typescript}
				slices.Sort(want)
				if !slices.Equal(ids, want) {
					t.Fatalf("suggested ids = %v; want %v", ids, want)
				}
			})

			t.Run("then the overlapping skill takes the strongest level and the most years", func(t *testing.T) {
				// arrange
				input := items

				// act
				proposal := evidence.Merge(graph, input)

				// assert
				goSuggestion := mustSuggest(t, proposal, golang)
				if goSuggestion.Level != 3 || goSuggestion.Years != 4 {
					t.Fatalf("Go suggestion = level %d, %v years; want level 3, 4 years", goSuggestion.Level, goSuggestion.Years)
				}
			})

			t.Run("then every source is kept, strongest evidence first", func(t *testing.T) {
				// arrange
				input := items

				// act
				proposal := evidence.Merge(graph, input)

				// assert
				goSuggestion := mustSuggest(t, proposal, golang)
				wantSources := []evidence.Source{evidence.SourceGitHub, evidence.SourceLinkedIn}
				if !slices.Equal(goSuggestion.Sources, wantSources) {
					t.Fatalf("sources = %v; want %v", goSuggestion.Sources, wantSources)
				}
				if len(goSuggestion.Evidence) != 2 || goSuggestion.Evidence[0].Source != evidence.SourceGitHub {
					t.Fatalf("evidence = %+v; want GitHub first, then LinkedIn", goSuggestion.Evidence)
				}
			})
		})

		t.Run("when the learner accepts every suggestion", func(t *testing.T) {
			t.Run("then the profile holds the proposed levels", func(t *testing.T) {
				// arrange
				proposal := evidence.Merge(graph, items)
				p := profile.New("learner-1")

				// act
				for _, s := range proposal.Suggestions {
					next, err := p.WithSkill(s.AsSkill())
					if err != nil {
						t.Fatalf("WithSkill: %v", err)
					}
					p = next
				}

				// assert
				if p.LevelOf(golang) != 3 || p.LevelOf(docker) != 2 || p.LevelOf(typescript) != 4 {
					t.Fatalf("profile skills = %+v; want Go 3, Docker 2, TypeScript 4", p.Skills)
				}
			})
		})
	})
}

func TestLearnerSeesWhichEvidenceWasSkipped(t *testing.T) {
	t.Run("given evidence with problems", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		cases := []struct {
			name string
			item evidence.Item
			want error
		}{
			{name: "a skill id not in the catalog", item: evidence.Item{Source: evidence.SourceResume, SkillID: 999999, Level: 3}, want: evidence.ErrUnknownSkill},
			{name: "a level above 5", item: evidence.Item{Source: evidence.SourceResume, SkillID: golang, Level: 8}, want: profile.ErrLevelOutOfRange},
			{name: "years that are not a number", item: evidence.Item{Source: evidence.SourceGitHub, SkillID: golang, Level: 2, Years: math.NaN()}, want: profile.ErrInvalidYears},
			{name: "infinite years", item: evidence.Item{Source: evidence.SourceGitHub, SkillID: golang, Level: 2, Years: math.Inf(1)}, want: profile.ErrInvalidYears},
			{name: "negative years", item: evidence.Item{Source: evidence.SourceLinkedIn, SkillID: golang, Level: 2, Years: -3}, want: profile.ErrInvalidYears},
			{name: "no source", item: evidence.Item{SkillID: golang, Level: 2}, want: evidence.ErrUnknownSource},
		}
		for _, tc := range cases {
			t.Run("when an item has "+tc.name, func(t *testing.T) {
				t.Run("then it is skipped with the reason and suggests nothing", func(t *testing.T) {
					// arrange
					items := []evidence.Item{tc.item}

					// act
					proposal := evidence.Merge(graph, items)

					// assert
					if len(proposal.Suggestions) != 0 {
						t.Fatalf("suggestions = %+v; want none", proposal.Suggestions)
					}
					if len(proposal.Skipped) != 1 || !errors.Is(proposal.Skipped[0].Reason, tc.want) {
						t.Fatalf("skipped = %+v; want one item with %v", proposal.Skipped, tc.want)
					}
				})
			})
		}
	})

	t.Run("given valid and invalid evidence together", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		items := []evidence.Item{
			{Source: evidence.SourceResume, SkillID: 999998, Level: 1},
			{Source: evidence.SourceResume, SkillID: golang, Level: 2},
			{Source: evidence.SourceAgent, SkillID: 999999, Level: 1},
		}

		t.Run("when it is merged", func(t *testing.T) {
			t.Run("then valid items are suggested and skipped items keep input order", func(t *testing.T) {
				// arrange
				input := items

				// act
				proposal := evidence.Merge(graph, input)

				// assert
				if len(proposal.Suggestions) != 1 || proposal.Suggestions[0].SkillID != golang {
					t.Fatalf("suggestions = %+v; want only Go", proposal.Suggestions)
				}
				if len(proposal.Skipped) != 2 || proposal.Skipped[0].Item.SkillID != 999998 || proposal.Skipped[1].Item.SkillID != 999999 {
					t.Fatalf("skipped = %+v; want the two unknown ids in input order", proposal.Skipped)
				}
			})
		})
	})

	t.Run("given no evidence at all", func(t *testing.T) {
		graph := loadCatalog(t)

		t.Run("when it is merged", func(t *testing.T) {
			t.Run("then the proposal is empty", func(t *testing.T) {
				// arrange
				var items []evidence.Item

				// act
				proposal := evidence.Merge(graph, items)

				// assert
				if len(proposal.Suggestions) != 0 || len(proposal.Skipped) != 0 {
					t.Fatalf("proposal = %+v; want empty", proposal)
				}
				if _, ok := proposal.For(1); ok {
					t.Fatalf("For found a suggestion in an empty proposal")
				}
			})
		})
	})
}

func TestLearnerImportsTheSameSkillTwiceFromOneSource(t *testing.T) {
	t.Run("given two resume matches for Go", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		items := []evidence.Item{
			{Source: evidence.SourceResume, SkillID: golang, Level: 2, Years: 1, Note: "summary"},
			{Source: evidence.SourceResume, SkillID: golang, Level: 3, Years: 2, Note: "last role"},
		}

		t.Run("when the evidence is merged", func(t *testing.T) {
			t.Run("then the source is listed once and both items are kept", func(t *testing.T) {
				// arrange
				input := items

				// act
				s := mustSuggest(t, evidence.Merge(graph, input), golang)

				// assert
				if !slices.Equal(s.Sources, []evidence.Source{evidence.SourceResume}) {
					t.Fatalf("sources = %v; want only resume", s.Sources)
				}
				if len(s.Evidence) != 2 || s.Evidence[0].Note != "last role" {
					t.Fatalf("evidence = %+v; want both items, strongest first", s.Evidence)
				}
			})
		})
	})
}

func TestLearnerImportsSourcesInAnyOrder(t *testing.T) {
	t.Run("given two sources with the same level for one skill", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		resume := evidence.Item{Source: evidence.SourceResume, SkillID: golang, Level: 3, Years: 2}
		github := evidence.Item{Source: evidence.SourceGitHub, SkillID: golang, Level: 3, Years: 2}

		t.Run("when the items arrive in either order", func(t *testing.T) {
			t.Run("then the suggestion is the same", func(t *testing.T) {
				// arrange
				forward := []evidence.Item{resume, github}
				backward := []evidence.Item{github, resume}

				// act
				first := mustSuggest(t, evidence.Merge(graph, forward), golang)
				second := mustSuggest(t, evidence.Merge(graph, backward), golang)

				// assert
				if first.Level != second.Level || first.Years != second.Years || !slices.Equal(first.Sources, second.Sources) || !slices.Equal(first.Evidence, second.Evidence) {
					t.Fatalf("suggestions differ: %+v vs %+v", first, second)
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

func mustSuggest(t *testing.T, proposal evidence.Proposal, id skills.ID) evidence.Suggestion {
	t.Helper()
	s, ok := proposal.For(id)
	if !ok {
		t.Fatalf("no suggestion for skill %d in %+v", id, proposal.Suggestions)
	}
	return s
}
