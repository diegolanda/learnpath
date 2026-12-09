package linkedin_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/ingest/linkedin"
	"github.com/diegolanda/learnpath/internal/profile"
	"github.com/diegolanda/learnpath/internal/skills"
)

func december2026() time.Time {
	return time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
}

func catalog(t *testing.T) *skills.Graph {
	t.Helper()
	graph, err := skills.Load()
	if err != nil {
		t.Fatalf("load skills: %v", err)
	}
	return graph
}

func readFixture(t *testing.T, name string) (app.Signals, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return linkedin.NewReader(catalog(t), december2026).Read(context.Background(), bytes.NewReader(data), int64(len(data)))
}

func item(t *testing.T, signals app.Signals, name string) (evidence.Item, bool) {
	t.Helper()
	sk, ok := catalog(t).FindByName(name)
	if !ok {
		t.Fatalf("%q is not in the catalog", name)
	}
	i := slices.IndexFunc(signals.Items, func(it evidence.Item) bool { return it.SkillID == sk.ID })
	if i < 0 {
		return evidence.Item{}, false
	}
	return signals.Items[i], true
}

func TestLearnerImportsLinkedInExport(t *testing.T) {
	t.Run("given a LinkedIn data export with skills and positions", func(t *testing.T) {
		t.Run("when the learner uploads it", func(t *testing.T) {
			t.Run("then listed skills and skills that positions mention become LinkedIn evidence with years", func(t *testing.T) {
				// arrange
				want := map[string]evidence.Item{
					"Python": {Level: profile.LevelIndependent, Years: 3.5},
					"Django": {Level: profile.LevelIndependent, Years: 3},
					"Docker": {Level: profile.LevelIndependent, Years: 3},
					"Pandas": {Level: profile.LevelAware, Years: 1.5},
					"Golang": {Level: profile.LevelAware, Years: 0},
				}

				// act
				signals, err := readFixture(t, "export.zip")

				// assert
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				for name, w := range want {
					got, ok := item(t, signals, name)
					if !ok || got.Source != evidence.SourceLinkedIn || got.Level != w.Level || got.Years != w.Years {
						t.Errorf("%s = %+v, found %v; want LinkedIn level %d with %g years", name, got, ok, w.Level, w.Years)
					}
				}
				if len(signals.Items) != len(want) || signals.Positions != 2 {
					t.Errorf("items %d, positions %d; want %d items and 2 positions", len(signals.Items), signals.Positions, len(want))
				}
			})

			t.Run("then the note says where the evidence comes from and a bad date is a warning", func(t *testing.T) {
				// arrange
				fixture := "export.zip"

				// act
				signals, err := readFixture(t, fixture)

				// assert
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				python, _ := item(t, signals, "Python")
				if python.Note != "Listed in Skills.csv, mentioned in 2 positions: Backend Developer, Data Intern" {
					t.Errorf("note = %q", python.Note)
				}
				if len(signals.Warnings) != 1 || !strings.Contains(signals.Warnings[0], `"Tester" was skipped`) {
					t.Errorf("warnings = %q; want the Tester position skipped", signals.Warnings)
				}
			})
		})
	})

	t.Run("given the invented demo export", func(t *testing.T) {
		t.Run("when the demo learner uses it", func(t *testing.T) {
			t.Run("then it reads like a real export", func(t *testing.T) {
				// arrange
				data, err := linkedin.DemoExport()
				if err != nil {
					t.Fatalf("DemoExport: %v", err)
				}

				// act
				signals, err := linkedin.NewReader(catalog(t), december2026).Read(context.Background(), bytes.NewReader(data), int64(len(data)))

				// assert
				if err != nil || signals.Positions != 3 {
					t.Fatalf("Read = %d positions, %v; want 3", signals.Positions, err)
				}
				if ts, ok := item(t, signals, "TypeScript"); !ok || ts.Level != profile.LevelIndependent {
					t.Errorf("TypeScript = %+v; want level 3 from a long position", ts)
				}
			})
		})
	})
}

func TestLearnerUploadsAFileThatIsNotAUsableExport(t *testing.T) {
	cases := []struct {
		name    string
		fixture string
		want    error
	}{
		{name: "a ZIP without Skills.csv", fixture: "no-skills.zip", want: app.ErrExportHasNoSkills},
		{name: "a ZIP whose CSV unpacks to more than the limit", fixture: "bomb.zip", want: app.ErrExportTooLarge},
		{name: "a file that is not a ZIP", fixture: "not-a-zip.zip", want: app.ErrNotLinkedInExport},
		{name: "a ZIP with two Skills.csv files", fixture: "two-skills.zip", want: app.ErrNotLinkedInExport},
		{name: "a Skills.csv without a Name column", fixture: "no-name-column.zip", want: app.ErrNotLinkedInExport},
	}
	for _, tc := range cases {
		t.Run("given "+tc.name, func(t *testing.T) {
			t.Run("when the learner uploads it", func(t *testing.T) {
				t.Run("then it is refused with a reason", func(t *testing.T) {
					// arrange
					fixture := tc.fixture

					// act
					_, err := readFixture(t, fixture)

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("Read error = %v; want %v", err, tc.want)
					}
				})
			})
		})
	}
}
