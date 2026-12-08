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

func TestLearnerIsAskedWhenSourcesDisagree(t *testing.T) {
	t.Run("given evidence for Go from LinkedIn and GitHub", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		linkedIn := func(level profile.Level, years float64) evidence.Item {
			return evidence.Item{Source: evidence.SourceLinkedIn, SkillID: golang, Level: level, Years: years}
		}
		gitHub := func(level profile.Level, years float64) evidence.Item {
			return evidence.Item{Source: evidence.SourceGitHub, SkillID: golang, Level: level, Years: years}
		}
		cases := []struct {
			name  string
			items []evidence.Item
			want  []evidence.ConflictField
		}{
			{name: "levels 1 and 4 conflict on level", items: []evidence.Item{linkedIn(1, 2), gitHub(4, 2)}, want: []evidence.ConflictField{evidence.ConflictLevel}},
			{name: "levels 2 and 3 do not conflict", items: []evidence.Item{linkedIn(2, 2), gitHub(3, 2)}},
			{name: "1 and 6 years conflict on years", items: []evidence.Item{linkedIn(3, 6), gitHub(3, 1)}, want: []evidence.ConflictField{evidence.ConflictYears}},
			{name: "levels 2 and 4 conflict on level", items: []evidence.Item{linkedIn(2, 2), gitHub(4, 2)}, want: []evidence.ConflictField{evidence.ConflictLevel}},
			{name: "0.5 and 2.5 years conflict on years", items: []evidence.Item{linkedIn(3, 0.5), gitHub(3, 2.5)}, want: []evidence.ConflictField{evidence.ConflictYears}},
			{name: "10 and 12 years do not conflict", items: []evidence.Item{linkedIn(3, 10), gitHub(3, 12)}},
			{name: "0.5 and 1 years do not conflict", items: []evidence.Item{linkedIn(3, 0.5), gitHub(3, 1)}},
			{name: "3 and 5 years do not conflict", items: []evidence.Item{linkedIn(3, 5), gitHub(3, 3)}},
			{name: "unknown years do not conflict with 6 years", items: []evidence.Item{linkedIn(3, 6), gitHub(3, 0)}},
			{name: "levels and years can both conflict", items: []evidence.Item{linkedIn(1, 8), gitHub(5, 1)}, want: []evidence.ConflictField{evidence.ConflictLevel, evidence.ConflictYears}},
			{name: "a single source never conflicts", items: []evidence.Item{gitHub(5, 9)}},
		}
		for _, tc := range cases {
			t.Run("when "+tc.name, func(t *testing.T) {
				t.Run("then the suggestion lists exactly those conflicts", func(t *testing.T) {
					// arrange
					items := tc.items

					// act
					s := mustSuggest(t, evidence.Merge(graph, items), golang)

					// assert
					var fields []evidence.ConflictField
					for _, c := range s.Conflicts {
						fields = append(fields, c.Field)
					}
					if !slices.Equal(fields, tc.want) || s.NeedsAnswer() != (len(tc.want) > 0) {
						t.Fatalf("conflicts = %v, needs answer = %v; want %v", fields, s.NeedsAnswer(), tc.want)
					}
				})
			})
		}

		t.Run("when the sources disagree on level", func(t *testing.T) {
			t.Run("then the conflict shows which source said what", func(t *testing.T) {
				// arrange
				items := []evidence.Item{gitHub(4, 2), linkedIn(1, 2)}

				// act
				s := mustSuggest(t, evidence.Merge(graph, items), golang)

				// assert
				if len(s.Conflicts) != 1 {
					t.Fatalf("conflicts = %+v; want one", s.Conflicts)
				}
				c := s.Conflicts[0]
				if c.Lowest().Source != evidence.SourceLinkedIn || c.Lowest().Level != 1 || c.Highest().Source != evidence.SourceGitHub || c.Highest().Level != 4 {
					t.Fatalf("conflict = %+v; want LinkedIn 1 against GitHub 4", c)
				}
				if s.Level != 4 {
					t.Fatalf("proposed level = %d; want the strongest, 4", s.Level)
				}
			})
		})
	})
}

func TestLearnerSeesEveryClaimInAConflict(t *testing.T) {
	t.Run("given three sources that disagree on Go", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		items := []evidence.Item{
			{Source: evidence.SourceResume, SkillID: golang, Level: 3, Years: 6},
			{Source: evidence.SourceLinkedIn, SkillID: golang, Level: 1, Years: 0},
			{Source: evidence.SourceGitHub, SkillID: golang, Level: 5, Years: 1},
		}

		t.Run("when the evidence is merged", func(t *testing.T) {
			t.Run("then the level conflict lists all three claims from low to high", func(t *testing.T) {
				// arrange
				input := items

				// act
				s := mustSuggest(t, evidence.Merge(graph, input), golang)

				// assert
				c := conflictOn(t, s, evidence.ConflictLevel)
				var sources []evidence.Source
				for _, claim := range c.Claims {
					sources = append(sources, claim.Source)
				}
				want := []evidence.Source{evidence.SourceLinkedIn, evidence.SourceResume, evidence.SourceGitHub}
				if !slices.Equal(sources, want) {
					t.Fatalf("level claims = %v; want %v", sources, want)
				}
			})

			t.Run("then the years conflict ignores the unknown years", func(t *testing.T) {
				// arrange
				input := items

				// act
				s := mustSuggest(t, evidence.Merge(graph, input), golang)

				// assert
				c := conflictOn(t, s, evidence.ConflictYears)
				if len(c.Claims) != 2 || c.Lowest().Source != evidence.SourceGitHub || c.Highest().Source != evidence.SourceResume {
					t.Fatalf("years claims = %+v; want GitHub 1 year then resume 6 years", c.Claims)
				}
				if len(s.Evidence) != 3 {
					t.Fatalf("evidence = %+v; want all three items kept", s.Evidence)
				}
			})
		})
	})

	t.Run("given two sources tied at the lowest level", func(t *testing.T) {
		graph := loadCatalog(t)
		golang := find(t, graph, "Go")
		items := []evidence.Item{
			{Source: evidence.SourceResume, SkillID: golang, Level: 1, Years: 2},
			{Source: evidence.SourceGitHub, SkillID: golang, Level: 4, Years: 2},
			{Source: evidence.SourceLinkedIn, SkillID: golang, Level: 1, Years: 2},
		}

		t.Run("when the items arrive in either order", func(t *testing.T) {
			t.Run("then the same source is reported as lowest", func(t *testing.T) {
				// arrange
				backward := slices.Clone(items)
				slices.Reverse(backward)

				// act
				first := conflictOn(t, mustSuggest(t, evidence.Merge(graph, items), golang), evidence.ConflictLevel)
				second := conflictOn(t, mustSuggest(t, evidence.Merge(graph, backward), golang), evidence.ConflictLevel)

				// assert
				if !slices.Equal(first.Claims, second.Claims) {
					t.Fatalf("claims differ: %+v vs %+v", first.Claims, second.Claims)
				}
				if first.Lowest().Source != evidence.SourceLinkedIn {
					t.Fatalf("lowest = %s; want linkedin, first by source name among the tied items", first.Lowest().Source)
				}
			})
		})
	})
}

func conflictOn(t *testing.T, s evidence.Suggestion, field evidence.ConflictField) evidence.Conflict {
	t.Helper()
	i := slices.IndexFunc(s.Conflicts, func(c evidence.Conflict) bool { return c.Field == field })
	if i < 0 {
		t.Fatalf("no %s conflict in %+v", field, s.Conflicts)
	}
	return s.Conflicts[i]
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
