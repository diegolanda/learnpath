package web_test

import (
	"testing"
)

func TestLearnerImportsResume(t *testing.T) {
	t.Run("given a learner with a Markdown resume file", func(t *testing.T) {
		t.Run("when they upload it in the Import panel", func(t *testing.T) {
			t.Run("then the reader gets the file text and the proposal shows a Resume chip", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				text := "# Invented resume\n- Shipped services with Docker.\n"

				// act
				res := s.upload("/import/resume", "resume-file", "resume.md", text)

				// assert
				if len(s.resume.read) != 1 || s.resume.read[0] != text {
					t.Fatalf("reader got %q; want the uploaded file text", s.resume.read)
				}
				mustContain(t, res, "Import from your resume", "read once, not kept · assessed by claude",
					`<span class="source-chip source-Resume">Resume</span>`, "Resume: Named in the resume")
			})
		})
	})
}
