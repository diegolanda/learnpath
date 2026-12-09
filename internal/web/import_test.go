package web_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/profile"
)

func importToken(t *testing.T, res response) string {
	t.Helper()
	_, rest, ok := strings.Cut(res.body, `name="import" value="`)
	if !ok {
		t.Fatalf("no import token in:\n%s", res.body)
	}
	token, _, _ := strings.Cut(rest, `"`)
	return token
}

func TestLearnerImportsGitHubProfile(t *testing.T) {
	t.Run("given a learner on the page", func(t *testing.T) {
		t.Run("when they open it", func(t *testing.T) {
			t.Run("then the GitHub row offers an import with the demo username and the client in use", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.get("/setup/evidence")

				// assert
				mustContain(t, res, `action="/import/github"`, `value="ana-rojas-demo"`, "via demo data")
				mustNotContain(t, res, "How you work", "import-proposal")
			})
		})

		t.Run("when they import their GitHub username", func(t *testing.T) {
			t.Run("then a proposal shows each skill with its source, level and note, and nothing is saved", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}})

				// assert
				if res.code != http.StatusOK {
					t.Fatalf("status = %d: %s", res.code, res.body)
				}
				golang := s.id("Golang")
				mustContain(t, res, "Import from GitHub · ana-rojas-demo", "4 repos read · assessed by claude",
					fmt.Sprintf(`name="accept" value="%d" checked`, golang), `<span class="source-chip source-GitHub">GitHub</span>`,
					"GitHub: Used in 1 of 4 public repos: go-katas", "Keep this working style:", "Builds small projects and tests them.")
				if len(s.store.profiles) != 0 {
					t.Fatalf("store = %v; want nothing saved", s.store.profiles)
				}
			})
		})

		t.Run("when the import proposes a lower level than one they already have", func(t *testing.T) {
			t.Run("then that row starts unticked so a save cannot lower the level by accident", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.post("/skills", url.Values{"name": {"Golang"}, "level": {"4"}, "years": {"3"}})

				// act
				res := s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}})

				// assert
				mustContain(t, res, fmt.Sprintf(`name="accept" value="%d">`, s.id("Golang")), "you have level 4", fmt.Sprintf(`name="accept" value="%d" checked`, s.id("React.js")))
			})
		})

		t.Run("when they accept one edited skill and the working style", func(t *testing.T) {
			t.Run("then only that skill and the style are saved and the How you work card appears", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				token := importToken(t, s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}}))
				golang := fmt.Sprint(s.id("Golang"))
				form := url.Values{"import": {token}, "accept": {golang}, "level-" + golang: {"3"}, "years-" + golang: {"1.5"}, "style": {"keep"}}

				// act
				res := s.post("/import/accept", form)

				// assert
				if res.code != http.StatusOK {
					t.Fatalf("status = %d: %s", res.code, res.body)
				}
				mustContain(t, res, "Saved 1 skill from the import and your working style.", "How you work", "Writes tests as a habit", "Ships in small, frequent commits")
				mustNotContain(t, res, "import-proposal")
				saved := s.store.profiles[learnerID]
				if len(saved.Skills) != 1 || saved.Skills[0] != (profile.Skill{ID: s.id("Golang"), Level: 3, Years: 1.5}) || saved.Style != s.agent.style {
					t.Fatalf("saved = %+v; want Go at level 3 with 1.5 years and the style", saved)
				}
			})
		})

		t.Run("when they discard the proposal", func(t *testing.T) {
			t.Run("then the proposal goes away and nothing is saved", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}})

				// act
				res := s.post("/import/cancel", url.Values{})

				// assert
				mustNotContain(t, res, "import-proposal")
				if len(s.store.profiles) != 0 {
					t.Fatalf("store = %v; want nothing saved", s.store.profiles)
				}
			})
		})

		t.Run("when a script imports and accepts through the JSON API", func(t *testing.T) {
			t.Run("then the proposal and the saved profile come back as JSON", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				imported := s.api(http.MethodPost, "/api/import/github", `{"username":"ana-rojas-demo"}`)
				body := fmt.Sprintf(`{"skills":[{"id":%d,"level":2,"years":1}],"style":{"learns_by":"read","tests_first":false,"small_steps":false,"summary":"Reads first."}}`, s.id("Golang"))

				// act
				res := s.api(http.MethodPost, "/api/import/accept", body)

				// assert
				var got app.Import
				if err := json.Unmarshal([]byte(imported.body), &got); err != nil || imported.code != http.StatusOK || len(got.Proposal.Suggestions) != 2 || len(got.GitHubWarnings) != 1 || len(got.Warnings) != 1 {
					t.Fatalf("import = %d %s; want a proposal with 2 skills, the GitHub warning and the agent warning", imported.code, imported.body)
				}
				for _, key := range []string{`"suggestions":[`, `"skill_id":`, `"sources":["github"]`, `"github_warnings":`} {
					mustContain(t, imported, key)
				}
				if res.code != http.StatusOK || s.store.profiles[learnerID].Style.LearnsBy != profile.LearnByReading {
					t.Fatalf("accept = %d %s; want the style saved", res.code, res.body)
				}
			})
		})
	})
}

func TestLearnerImportsWhenGitHubIsUnreachable(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		code    int
		message string
	}{
		{name: "GitHub cannot be reached", err: app.ErrGitHubUnreachable, code: http.StatusBadGateway, message: "GitHub cannot be reached. Check your connection and try again. Your profile did not change."},
		{name: "the rate limit is used up", err: app.ErrGitHubRateLimited, code: http.StatusTooManyRequests, message: "Try again in an hour, or run gh auth login and restart learnpath."},
		{name: "the user does not exist", err: app.ErrGitHubUserNotFound, code: http.StatusNotFound, message: "No GitHub user has that name."},
		{name: "the username is not valid", err: app.ErrInvalidGitHubUsername, code: http.StatusBadRequest, message: "That is not a GitHub username."},
		{name: "GitHub refuses the request", err: app.ErrGitHubRefused, code: http.StatusBadGateway, message: "GitHub refused the request."},
	}
	for _, tc := range cases {
		t.Run("given "+tc.name, func(t *testing.T) {
			t.Run("when the learner imports", func(t *testing.T) {
				t.Run("then the page explains what happened and no proposal appears", func(t *testing.T) {
					// arrange
					s := newSite(t, false)
					s.github.err = fmt.Errorf("import x: %w", tc.err)

					// act
					res := s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}})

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

	t.Run("given a proposal that is no longer open", func(t *testing.T) {
		cases := []struct {
			name   string
			before func(s site, token string)
		}{
			{name: "the learner discarded it", before: func(s site, _ string) { s.post("/import/cancel", url.Values{}) }},
			{name: "a newer import replaced it", before: func(s site, _ string) {
				s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}})
			}},
		}
		for _, tc := range cases {
			t.Run("when "+tc.name+" and the old form saves rows only", func(t *testing.T) {
				t.Run("then nothing is saved and they are asked to import again", func(t *testing.T) {
					// arrange
					s := newSite(t, false)
					token := importToken(t, s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}}))
					tc.before(s, token)
					golang := fmt.Sprint(s.id("Golang"))
					form := url.Values{"import": {token}, "accept": {golang}, "level-" + golang: {"2"}}

					// act
					res := s.post("/import/accept", form)

					// assert
					if res.code != http.StatusConflict || len(s.store.profiles) != 0 {
						t.Fatalf("status = %d, store %v; want 409 and nothing saved", res.code, s.store.profiles)
					}
					mustContain(t, res, "Import again")
				})
			})
		}
	})

	t.Run("given an open proposal", func(t *testing.T) {
		t.Run("when the form sends a skill that the import did not propose", func(t *testing.T) {
			t.Run("then the save is refused", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				token := importToken(t, s.post("/import/github", url.Values{"username": {"ana-rojas-demo"}}))
				docker := fmt.Sprint(s.id("Docker"))
				form := url.Values{"import": {token}, "accept": {docker}, "level-" + docker: {"5"}}

				// act
				res := s.post("/import/accept", form)

				// assert
				if res.code != http.StatusBadRequest || len(s.store.profiles) != 0 {
					t.Fatalf("status = %d, store %v; want 400 and nothing saved", res.code, s.store.profiles)
				}
			})
		})
	})

	t.Run("given the server restarted after the import", func(t *testing.T) {
		t.Run("when the learner keeps the working style", func(t *testing.T) {
			t.Run("then they are asked to import again", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.post("/import/accept", url.Values{"style": {"keep"}})

				// assert
				if res.code != http.StatusConflict {
					t.Fatalf("status = %d; want 409", res.code)
				}
				mustContain(t, res, "Import again")
			})
		})
	})
}
