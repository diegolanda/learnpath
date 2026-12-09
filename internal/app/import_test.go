package app_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/profile"
)

type fakeGitHub struct {
	signals app.Signals
	err     error
	asked   []string
}

func (f *fakeGitHub) Fetch(_ context.Context, username string) (app.Signals, error) {
	f.asked = append(f.asked, username)
	return f.signals, f.err
}

var buildsWithTests = profile.WorkingStyle{LearnsBy: profile.LearnByBuilding, TestsFirst: true, Summary: "Learns by building, writes tests."}

func githubLearner(c catalog) (*fakeGitHub, *fakeAgent) {
	source := &fakeGitHub{signals: app.Signals{
		Items: []evidence.Item{
			{Source: evidence.SourceGitHub, SkillID: c.id("TypeScript"), Level: profile.LevelIndependent, Years: 3, Note: "Used in 3 of 4 public repos"},
			{Source: evidence.SourceGitHub, SkillID: c.id("Golang"), Level: profile.LevelGuided, Note: "Used in 1 of 4 public repos"},
		},
		Repos:    4,
		Warnings: []string{"empty-repo: the repo is empty."},
	}}
	agent := backendAgent(c)
	agent.assessment = app.Assessment{
		Items:   []evidence.Item{{Source: evidence.SourceAgent, SkillID: c.id("TypeScript"), Level: profile.LevelProficient, Years: 4, Note: "typed APIs with tests"}},
		Style:   buildsWithTests,
		Outcome: app.Outcome{Source: "claude"},
	}
	return source, agent
}

func TestLearnerImportsGitHubProfile(t *testing.T) {
	t.Run("given a learner with public repos and an agent that assesses them", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()

		t.Run("when they import their GitHub username", func(t *testing.T) {
			t.Run("then they get a proposal from GitHub and the agent, and nothing is saved", func(t *testing.T) {
				// arrange
				source, agent := githubLearner(c)
				store := newMemoryStore()
				svc := app.NewService(c.graph, store, agent, app.Sources{GitHub: source})

				// act
				imported, err := svc.ImportGitHub(ctx, "  lena-test ")

				// assert
				if err != nil {
					t.Fatalf("import: %v", err)
				}
				typescript, ok := imported.Proposal.For(c.id("TypeScript"))
				if !ok || typescript.Level != profile.LevelProficient || len(typescript.Sources) != 2 {
					t.Fatalf("TypeScript = %+v; want level 4 from GitHub and the agent", typescript)
				}
				if imported.Style != buildsWithTests || imported.Source != "claude" || imported.Repos != 4 || len(imported.GitHubWarnings) != 1 {
					t.Fatalf("import = %+v; want the agent style, its source, 4 repos and the GitHub warning", imported)
				}
				if source.asked[0] != "lena-test" || len(agent.assessed) != 1 || len(agent.assessed[0].Items) != 2 {
					t.Fatalf("asked %q, assessed %v; want the trimmed name and the GitHub signals sent to the agent", source.asked, agent.assessed)
				}
				if len(store.profiles) != 0 {
					t.Fatalf("store = %v; want nothing saved before the learner accepts", store.profiles)
				}
			})
		})

		t.Run("when they accept edited skills and the proposed style", func(t *testing.T) {
			t.Run("then only the accepted skills and the style are saved", func(t *testing.T) {
				// arrange
				source, agent := githubLearner(c)
				svc := app.NewService(c.graph, newMemoryStore(), agent, app.Sources{GitHub: source})
				edited := profile.Skill{ID: c.id("TypeScript"), Level: profile.LevelIndependent, Years: 4}
				skipped := profile.Skill{ID: c.id("Golang"), Level: profile.LevelNone}

				// act
				p, err := svc.AcceptImport(ctx, learnerID, app.Accepted{Skills: []profile.Skill{edited, skipped}, Style: buildsWithTests})

				// assert
				if err != nil {
					t.Fatalf("accept: %v", err)
				}
				if len(p.Skills) != 1 || p.Skills[0] != edited || p.Style != buildsWithTests {
					t.Fatalf("profile = %+v; want the edited TypeScript skill and the style only", p)
				}
			})
		})

		t.Run("when they open a step brief after accepting the style", func(t *testing.T) {
			t.Run("then the agent writes the brief for that style", func(t *testing.T) {
				// arrange
				source, agent := githubLearner(c)
				svc := app.NewService(c.graph, newMemoryStore(), agent, app.Sources{GitHub: source})
				if _, err := svc.SetGoal(ctx, learnerID, profile.GoalRole, backendGoal); err != nil {
					t.Fatalf("set goal: %v", err)
				}
				if _, err := svc.AcceptImport(ctx, learnerID, app.Accepted{Style: buildsWithTests}); err != nil {
					t.Fatalf("accept: %v", err)
				}
				next := mustPath(t, svc).Progress.Next.SkillID

				// act
				_, err := svc.StepBrief(ctx, learnerID, next)

				// assert
				if err != nil || len(agent.briefStyle) != 1 || agent.briefStyle[0] != buildsWithTests {
					t.Fatalf("brief styles = %v, %v; want the accepted style", agent.briefStyle, err)
				}
			})
		})

		t.Run("when the accepted rows hold a skill that is not in the catalog", func(t *testing.T) {
			t.Run("then nothing is saved and the profile keeps its skills", func(t *testing.T) {
				// arrange
				source, agent := githubLearner(c)
				svc := app.NewService(c.graph, newMemoryStore(), agent, app.Sources{GitHub: source})
				before, err := svc.SetSkill(ctx, learnerID, profile.Skill{ID: c.id("TypeScript"), Level: profile.LevelProficient, Years: 6})
				if err != nil {
					t.Fatalf("set skill: %v", err)
				}
				rows := []profile.Skill{{ID: c.id("TypeScript"), Level: profile.LevelGuided}, {ID: c.unknownID(), Level: profile.LevelGuided}}

				// act
				_, err = svc.AcceptImport(ctx, learnerID, app.Accepted{Skills: rows, Style: buildsWithTests})

				// assert
				after := mustProfile(t, svc)
				if !errors.Is(err, app.ErrUnknownSkill) || after.LevelOf(c.id("TypeScript")) != before.LevelOf(c.id("TypeScript")) || !after.Style.IsZero() {
					t.Fatalf("accept error = %v, profile %+v; want ErrUnknownSkill and the profile unchanged", err, after)
				}
			})
		})
	})
}

func TestLearnerImportsWhenGitHubIsUnreachable(t *testing.T) {
	t.Run("given GitHub cannot be reached", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()

		t.Run("when the learner imports", func(t *testing.T) {
			t.Run("then the import fails with the reason, the agent is not asked and the profile is unchanged", func(t *testing.T) {
				// arrange
				source, agent := githubLearner(c)
				source.err = app.ErrGitHubUnreachable
				store := newMemoryStore()
				svc := app.NewService(c.graph, store, agent, app.Sources{GitHub: source})

				// act
				_, err := svc.ImportGitHub(ctx, "lena-test")

				// assert
				if !errors.Is(err, app.ErrGitHubUnreachable) || len(agent.assessed) != 0 || len(store.profiles) != 0 {
					t.Fatalf("error %v, assessed %d, store %v; want ErrGitHubUnreachable and no other effect", err, len(agent.assessed), store.profiles)
				}
			})
		})
	})

	t.Run("given GitHub answers but every LLM provider fails", func(t *testing.T) {
		c := loadCatalog(t)
		ctx := context.Background()

		t.Run("when the learner imports", func(t *testing.T) {
			t.Run("then the proposal comes from GitHub alone and is marked degraded", func(t *testing.T) {
				// arrange
				source, agent := githubLearner(c)
				rules := profile.WorkingStyle{LearnsBy: profile.LearnByBuilding, Summary: "Learns by building."}
				agent.assessment = app.Assessment{Style: rules, Outcome: app.Outcome{Source: "fallback", Degraded: true}}
				svc := app.NewService(c.graph, newMemoryStore(), agent, app.Sources{GitHub: source})

				// act
				imported, err := svc.ImportGitHub(ctx, "lena-test")

				// assert
				if err != nil {
					t.Fatalf("import: %v", err)
				}
				typescript, _ := imported.Proposal.For(c.id("TypeScript"))
				if !imported.Degraded || imported.Style != rules || typescript.Level != profile.LevelIndependent || len(imported.Proposal.Suggestions) != 2 {
					t.Fatalf("import = %+v; want GitHub levels, the rule-based style and the degraded mark", imported)
				}
			})
		})
	})

	t.Run("given the server runs without a GitHub source", func(t *testing.T) {
		c := loadCatalog(t)

		t.Run("when the learner imports", func(t *testing.T) {
			t.Run("then the import is refused as not set up", func(t *testing.T) {
				// arrange
				svc, _ := newService(c, &fakeAgent{})

				// act
				_, err := svc.ImportGitHub(context.Background(), "lena-test")

				// assert
				if !errors.Is(err, app.ErrGitHubOff) {
					t.Fatalf("error = %v; want ErrGitHubOff", err)
				}
			})
		})
	})
}

type fakeLinkedIn struct {
	signals app.Signals
}

func (f fakeLinkedIn) Read(context.Context, io.ReaderAt, int64) (app.Signals, error) {
	return f.signals, nil
}

func TestLearnerImportsLinkedInExport(t *testing.T) {
	t.Run("given a learner with a LinkedIn export", func(t *testing.T) {
		c := loadCatalog(t)

		t.Run("when they upload it", func(t *testing.T) {
			t.Run("then they get a LinkedIn proposal without asking the agent, and nothing is saved", func(t *testing.T) {
				// arrange
				agent := &fakeAgent{}
				source := fakeLinkedIn{signals: app.Signals{Positions: 2, Items: []evidence.Item{
					{Source: evidence.SourceLinkedIn, SkillID: c.id("Python"), Level: profile.LevelIndependent, Years: 3.5, Note: "Listed in Skills.csv"},
				}}}
				store := newMemoryStore()
				svc := app.NewService(c.graph, store, agent, app.Sources{LinkedIn: source})

				// act
				imported, err := svc.ImportLinkedIn(context.Background(), strings.NewReader("zip"), 3)

				// assert
				python, ok := imported.Proposal.For(c.id("Python"))
				if err != nil || !ok || python.Level != profile.LevelIndependent || imported.Origin != evidence.SourceLinkedIn || imported.Positions != 2 {
					t.Fatalf("import = %+v, %v; want a LinkedIn proposal with Python at level 3", imported, err)
				}
				if len(agent.assessed) != 0 || !imported.Style.IsZero() || len(store.profiles) != 0 {
					t.Fatalf("assessed %d, style %+v, store %v; want no agent call, no style and nothing saved", len(agent.assessed), imported.Style, store.profiles)
				}
			})
		})
	})
}
