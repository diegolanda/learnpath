package resume_test

import (
	"context"
	"slices"
	"testing"

	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/ingest/resume"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

func TestLearnerImportsTheDemoResume(t *testing.T) {
	t.Run("given the invented Markdown resume", func(t *testing.T) {
		graph, err := skills.Load()
		if err != nil {
			t.Fatalf("load skills: %v", err)
		}

		t.Run("when the learner imports it", func(t *testing.T) {
			t.Run("then each catalog skill it names is level-1 resume evidence, and English words are not skills", func(t *testing.T) {
				// arrange
				reader := resume.NewReader(graph)

				// act
				signals, err := reader.Read(context.Background(), resume.DemoText)

				// assert
				if err != nil {
					t.Fatalf("read: %v", err)
				}
				var names []string
				for _, it := range signals.Items {
					if it.Source != evidence.SourceResume || it.Level != profile.LevelAware {
						t.Fatalf("item %+v; want level-1 resume evidence", it)
					}
					s, _ := graph.ByID(it.SkillID)
					names = append(names, s.Name)
				}
				want := []string{"Golang", "React.js", "JavaScript", "TypeScript", "Jest", "GitHub Actions", "Node.js", "Express.js", "REST API", "PostgreSQL", "GraphQL", "Docker", "HTML", "CSS"}
				if !slices.Equal(names, want) {
					t.Fatalf("skills = %v; want %v, without Design or Mobile from plain words", names, want)
				}
				if signals.ResumeText != resume.DemoText {
					t.Fatalf("resume text was not passed on for the agent")
				}
			})
		})
	})
}
