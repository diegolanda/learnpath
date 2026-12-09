package web_test

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
)

func TestLearnerImportsLinkedInExport(t *testing.T) {
	t.Run("given a learner with their LinkedIn data export", func(t *testing.T) {
		t.Run("when they upload it and save the proposed skill", func(t *testing.T) {
			t.Run("then the proposal shows a LinkedIn chip and only the ticked skill is saved", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				proposal := s.upload("/import/linkedin", "export", "export.zip", "invented zip bytes")
				mustContain(t, proposal, "Import from your LinkedIn export", "3 positions read · levels from the export",
					`<span class="source-chip source-LinkedIn">LinkedIn</span>`, "LinkedIn: Listed in Skills.csv, mentioned in 1 position: Full Stack Developer")
				mustNotContain(t, proposal, "Keep this working style")
				graphql := fmt.Sprint(s.id("GraphQL"))
				form := url.Values{"import": {importToken(t, proposal)}, "accept": {graphql}, "level-" + graphql: {"2"}, "years-" + graphql: {"2.5"}}

				// act
				res := s.post("/import/accept", form)

				// assert
				if res.code != http.StatusOK || s.linkedin.read[0] != "invented zip bytes" {
					t.Fatalf("status = %d, read %q: %s", res.code, s.linkedin.read, res.body)
				}
				saved := s.store.profiles[learnerID]
				if len(saved.Skills) != 1 || saved.Skills[0] != (profile.Skill{ID: s.id("GraphQL"), Level: 2, Years: 2.5}) || !saved.Style.IsZero() {
					t.Fatalf("saved = %+v; want GraphQL only and no style", saved)
				}
			})
		})

		t.Run("when they use the invented demo export", func(t *testing.T) {
			t.Run("then the demo bytes are read and the proposal opens", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.post("/import/linkedin/demo", url.Values{})

				// assert
				mustContain(t, res, "Import from your LinkedIn export")
				if len(s.linkedin.read) != 1 || s.linkedin.read[0] != "invented demo export" {
					t.Fatalf("read = %q; want the demo export", s.linkedin.read)
				}
			})
		})
	})
}

func TestLearnerUploadsAnExportWithoutSkills(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		code    int
		message string
	}{
		{name: "a ZIP without Skills.csv", err: app.ErrExportHasNoSkills, code: http.StatusBadRequest, message: "This ZIP has no Skills.csv. Upload the full data export that LinkedIn emails you"},
		{name: "a file that is not an export", err: app.ErrNotLinkedInExport, code: http.StatusBadRequest, message: "This file is not a LinkedIn data export ZIP."},
		{name: "an export over the size limits", err: app.ErrExportTooLarge, code: http.StatusRequestEntityTooLarge, message: "This export is too large."},
	}
	for _, tc := range cases {
		t.Run("given "+tc.name, func(t *testing.T) {
			t.Run("when the learner uploads it", func(t *testing.T) {
				t.Run("then the page says what is wrong and no proposal opens", func(t *testing.T) {
					// arrange
					s := newSite(t, false)
					s.linkedin.err = fmt.Errorf("import from LinkedIn: %w", tc.err)

					// act
					res := s.upload("/import/linkedin", "export", "partial.zip", "invented zip bytes")

					// assert
					if res.code != tc.code {
						t.Fatalf("status = %d; want %d", res.code, tc.code)
					}
					mustContain(t, res, tc.message)
					mustNotContain(t, res, "import-proposal")
				})
			})
		})
	}
}
