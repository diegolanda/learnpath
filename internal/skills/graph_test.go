package skills_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/diegolanda/learnpath/internal/skills"
)

func TestLearnerNamesSkillsTheWayTheyTalk(t *testing.T) {
	t.Run("given the embedded catalog", func(t *testing.T) {
		graph := loadCatalog(t)

		t.Run("when the learner types a known name or alias", func(t *testing.T) {
			cases := []struct {
				typed string
				want  string
			}{
				{typed: "Golang", want: "Golang"},
				{typed: "Go", want: "Golang"},
				{typed: "go", want: "Golang"},
				{typed: "React", want: "React.js"},
				{typed: "react", want: "React.js"},
				{typed: "REACT.JS", want: "React.js"},
				{typed: "  typescript  ", want: "TypeScript"},
				{typed: "node", want: "Node.js"},
				{typed: "Nodejs", want: "Node.js"},
				{typed: "k8s", want: "Kubernetes"},
				{typed: "Postgres", want: "PostgreSQL"},
				{typed: "React Native", want: "React Native"},
				{typed: "c#", want: "C#"},
			}
			for _, tc := range cases {
				t.Run("then "+tc.typed+" resolves to "+tc.want, func(t *testing.T) {
					// arrange
					typed := tc.typed

					// act
					skill, ok := graph.FindByName(typed)

					// assert
					if !ok || skill.Name != tc.want {
						t.Fatalf("FindByName(%q) = %q, %v; want %q", typed, skill.Name, ok, tc.want)
					}
				})
			}
		})

		t.Run("when the learner types a skill that is not in the catalog", func(t *testing.T) {
			t.Run("then nothing is found", func(t *testing.T) {
				// arrange
				typed := "COBOL"

				// act
				_, ok := graph.FindByName(typed)

				// assert
				if ok {
					t.Fatalf("FindByName(%q) found a skill; want none", typed)
				}
			})
		})
	})
}

func TestLearnerSeesPrerequisitesOfATarget(t *testing.T) {
	t.Run("given the embedded catalog", func(t *testing.T) {
		graph := loadCatalog(t)

		t.Run("when the target sits two levels below a root", func(t *testing.T) {
			t.Run("then ancestors come root first", func(t *testing.T) {
				// arrange
				angular := mustFind(t, graph, "Angular")

				// act
				chain := graph.Ancestors(angular.ID)

				// assert
				assertNames(t, chain, "JavaScript", "TypeScript")
			})
		})

		t.Run("when the target is Next.js", func(t *testing.T) {
			t.Run("then JavaScript comes before Node.js", func(t *testing.T) {
				// arrange
				nextJS := mustFind(t, graph, "Next.js")

				// act
				chain := graph.Ancestors(nextJS.ID)

				// assert
				assertNames(t, chain, "JavaScript", "Node.js")
			})
		})

		t.Run("when the target is a root", func(t *testing.T) {
			t.Run("then it has no prerequisites", func(t *testing.T) {
				// arrange
				golang := mustFind(t, graph, "Go")

				// act
				chain := graph.Ancestors(golang.ID)

				// assert
				assertNames(t, chain)
			})
		})

		t.Run("when the target id is unknown", func(t *testing.T) {
			t.Run("then it has no prerequisites", func(t *testing.T) {
				// arrange
				unknown := skills.ID(999999)

				// act
				chain := graph.Ancestors(unknown)

				// assert
				assertNames(t, chain)
			})
		})

		t.Run("when the learner opens a parent skill", func(t *testing.T) {
			t.Run("then its children are listed by name", func(t *testing.T) {
				// arrange
				sql := mustFind(t, graph, "SQL")

				// act
				children := graph.Children(sql.ID)

				// assert
				assertNames(t, children, "MSSQL", "MySQL", "Oracle", "PostgreSQL", "SQLite")
			})

			t.Run("then changing the returned list does not change the catalog", func(t *testing.T) {
				// arrange
				sql := mustFind(t, graph, "SQL")
				children := graph.Children(sql.ID)
				children[0] = skills.Skill{Name: "Changed"}

				// act
				again := graph.Children(sql.ID)

				// assert
				assertNames(t, again, "MSSQL", "MySQL", "Oracle", "PostgreSQL", "SQLite")
			})

			t.Run("then each child points back to it", func(t *testing.T) {
				// arrange
				sql := mustFind(t, graph, "SQL")

				// act
				children := graph.Children(sql.ID)

				// assert
				for _, child := range children {
					got, ok := graph.ByID(child.ID)
					if !ok || got.ParentID != sql.ID {
						t.Fatalf("child %q has parent %d; want %d", child.Name, got.ParentID, sql.ID)
					}
				}
			})
		})
	})
}

func TestLearnerLooksUpSkillsThatDoNotExist(t *testing.T) {
	t.Run("given the embedded catalog", func(t *testing.T) {
		graph := loadCatalog(t)

		t.Run("when the learner opens a skill with no children", func(t *testing.T) {
			t.Run("then the list is empty", func(t *testing.T) {
				// arrange
				leaf := mustFind(t, graph, "Angular")

				// act
				children := graph.Children(leaf.ID)

				// assert
				assertNames(t, children)
			})
		})

		t.Run("when the learner asks for an unknown id", func(t *testing.T) {
			t.Run("then ByID finds nothing", func(t *testing.T) {
				// arrange
				unknown := skills.ID(999999)

				// act
				_, ok := graph.ByID(unknown)

				// assert
				if ok {
					t.Fatalf("ByID(%d) found a skill; want none", unknown)
				}
			})

			t.Run("then it has no children", func(t *testing.T) {
				// arrange
				unknown := skills.ID(999999)

				// act
				children := graph.Children(unknown)

				// assert
				assertNames(t, children)
			})
		})
	})
}

func TestAppRefusesToStartWithABrokenCatalog(t *testing.T) {
	t.Run("given a skills file with a broken structure", func(t *testing.T) {
		cases := []struct {
			fixture string
			want    error
		}{
			{fixture: "duplicate_id.json", want: skills.ErrDuplicateID},
			{fixture: "duplicate_name.json", want: skills.ErrDuplicateName},
			{fixture: "unknown_parent.json", want: skills.ErrUnknownParent},
			{fixture: "cycle.json", want: skills.ErrCycle},
			{fixture: "self_parent.json", want: skills.ErrCycle},
			{fixture: "invalid_id.json", want: skills.ErrInvalidID},
			{fixture: "blank_name.json", want: skills.ErrEmptyName},
			{fixture: "too_deep.json", want: skills.ErrTooDeep},
		}
		for _, tc := range cases {
			t.Run("when "+tc.fixture+" is parsed", func(t *testing.T) {
				t.Run("then it fails with "+tc.want.Error(), func(t *testing.T) {
					// arrange
					data := readFixture(t, tc.fixture)

					// act
					_, err := skills.Parse(data)

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("Parse(%s) error = %v; want %v", tc.fixture, err, tc.want)
					}
				})
			})
		}
	})

	t.Run("given a skills file that lists children before their parents", func(t *testing.T) {
		t.Run("when it is parsed", func(t *testing.T) {
			t.Run("then ancestors still come root first", func(t *testing.T) {
				// arrange
				data := readFixture(t, "child_before_parent.json")

				// act
				graph, err := skills.Parse(data)

				// assert
				if err != nil {
					t.Fatalf("Parse: %v", err)
				}
				assertNames(t, graph.Ancestors(3), "Alpha", "Beta")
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

func mustFind(t *testing.T, graph *skills.Graph, name string) skills.Skill {
	t.Helper()
	skill, ok := graph.FindByName(name)
	if !ok {
		t.Fatalf("skill %q not in catalog", name)
	}
	return skill
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return data
}

func assertNames(t *testing.T, got []skills.Skill, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d skills %v; want %v", len(got), got, want)
	}
	for i, s := range got {
		if s.Name != want[i] {
			t.Fatalf("skill %d = %q; want %q (all: %v)", i, s.Name, want[i], got)
		}
	}
}
