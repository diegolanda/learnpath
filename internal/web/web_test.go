package web_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
)

func TestLearnerOpensThePage(t *testing.T) {
	t.Run("given a learner with skills and a resolved goal", func(t *testing.T) {
		t.Run("when they open the app", func(t *testing.T) {
			t.Run("then they land on the dashboard with the gap, the path and links back to the setup", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.post("/skills", url.Values{"name": {"TypeScript"}, "level": {"4"}, "years": {"6"}})
				s.setGoal(backendGoal)
				home := s.get("/")

				// act
				res := s.get(home.header.Get("Location"))

				// assert
				if home.code != http.StatusSeeOther || home.header.Get("Location") != "/dashboard" {
					t.Fatalf("status = %d, location %q; want a redirect to /dashboard", home.code, home.header.Get("Location"))
				}
				mustContain(t, res, "Missing for this goal", "Learning path and progress", `href="/setup/evidence"`, "Edit evidence", "Change goal")
				mustNotContain(t, res, "Import evidence", `class="goal-form"`)
			})
		})
	})

	t.Run("given a learner with no profile yet", func(t *testing.T) {
		t.Run("when they open the page", func(t *testing.T) {
			t.Run("then they are sent to step 1 of the setup wizard", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.get("/")

				// assert
				if res.code != http.StatusSeeOther || res.header.Get("Location") != "/setup/ai" {
					t.Fatalf("status = %d, location %q; want a redirect to /setup/ai", res.code, res.header.Get("Location"))
				}
			})

			t.Run("then step 1 shows the stepper, the AI providers and the unused LLM badge", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.get("/setup/ai")

				// assert
				if res.code != http.StatusOK {
					t.Fatalf("status = %d", res.code)
				}
				mustContain(t, res, `aria-current="step"`, "Connect your AI", "claude CLI", "ANTHROPIC_API_KEY", "Continue without AI", "LLM: claude · not used yet", "/static/htmx.min.js")
				mustNotContain(t, res, "Import evidence", "Learning path and progress")
			})

			t.Run("then the page script is served", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.get("/static/htmx.min.js")

				// assert
				if res.code != http.StatusOK || !strings.Contains(res.body, "htmx") {
					t.Fatalf("status = %d; want the htmx script", res.code)
				}
			})
		})
	})
}

func TestLearnerEntersSkillsByHand(t *testing.T) {
	t.Run("given a learner on the page", func(t *testing.T) {
		t.Run("when they add TypeScript at level 4 with 6 years", func(t *testing.T) {
			t.Run("then the skill table shows TypeScript at level 4", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				form := url.Values{"name": {"TypeScript"}, "level": {"4"}, "years": {"6"}}

				// act
				res := s.post("/skills", form)

				// assert
				if res.code != http.StatusOK {
					t.Fatalf("status = %d: %s", res.code, res.body)
				}
				mustContain(t, res, `<span class="strong skill-name">TypeScript</span>`, `aria-label="Level 4 of 5"`, `value="6"`)
			})
		})

		t.Run("when they type a skill name that is not in the catalog", func(t *testing.T) {
			t.Run("then the request is refused with a visible message", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				form := url.Values{"name": {"Invented Framework"}, "level": {"3"}}

				// act
				res := s.post("/skills", form)

				// assert
				if res.code != http.StatusBadRequest {
					t.Fatalf("status = %d; want 400", res.code)
				}
				mustContain(t, res, "notice-error", "no skill in the catalog has that name")
			})
		})

		t.Run("when the browser has no JavaScript and posts the form", func(t *testing.T) {
			t.Run("then the browser goes back to the page", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				form := url.Values{"name": {"TypeScript"}, "level": {"4"}}
				req := httptest.NewRequest(http.MethodPost, "/skills", strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

				// act
				res := s.do(req)

				// assert
				if res.code != http.StatusSeeOther || res.header.Get("Location") != "/" {
					t.Fatalf("status = %d, location %q; want a redirect to /", res.code, res.header.Get("Location"))
				}
			})
		})
	})
}

func TestLearnerSetsAGoalInTheBrowser(t *testing.T) {
	t.Run("given a learner with no goal", func(t *testing.T) {
		t.Run("when they resolve the backend goal", func(t *testing.T) {
			t.Run("then the gap, the ordered path and the agent's reasons appear, with the LLM badge", func(t *testing.T) {
				// arrange
				s := newSite(t, false)

				// act
				res := s.setGoal(backendGoal)

				// assert
				mustContain(t, res, "resolved by: claude", "invented reason for "+backendGoal, "Prerequisite of REST API", `id="llm-badge" class="badge badge-ok" hx-swap-oob="true"`, "LLM: claude<", `id="llm-banner" hx-swap-oob="innerHTML"`)
				mustNotContain(t, res, `class="banner"`, "<!doctype")
				_, steps, _ := strings.Cut(res.body, `<ol class="steps">`)
				if api, rest := strings.Index(steps, ">API</span>"), strings.Index(steps, ">REST API</span>"); api < 0 || api > rest {
					t.Fatalf("API must come before REST API on the path")
				}
			})
		})

		t.Run("when every LLM provider fails", func(t *testing.T) {
			t.Run("then the amber badge and the degraded banner appear", func(t *testing.T) {
				// arrange
				s := newSite(t, true)

				// act
				res := s.setGoal(backendGoal)

				// assert
				mustContain(t, res, "LLM: fallback · rule-based", "badge-degraded", `<div class="banner"><strong>The LLM is unavailable`, "claude: timed out after 45s")
			})
		})
	})
}

func TestLearnerSwitchesGoalMidPath(t *testing.T) {
	t.Run("given a learner on the backend path", func(t *testing.T) {
		t.Run("when they resolve a different goal", func(t *testing.T) {
			t.Run("then they see the diff and the saved goal does not change", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)

				// act
				res := s.post("/goal", url.Values{"kind": {"role"}, "text": {pythonGoal}})

				// assert
				mustContain(t, res, "If you change the goal to “"+pythonGoal+"”", "Apply new path", "Keep current goal")
				saved := s.api(http.MethodGet, "/api/profile", "")
				mustContain(t, saved, backendGoal)
			})
		})

		t.Run("when they keep the current goal after a preview", func(t *testing.T) {
			t.Run("then the diff card closes and the goal stays", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)
				s.post("/goal", url.Values{"kind": {"role"}, "text": {pythonGoal}})

				// act
				res := s.get("/goal/keep")

				// assert
				mustNotContain(t, res, "If you change the goal")
				mustContain(t, res, `value="`+backendGoal+`"`)
			})
		})

		t.Run("when they apply the previewed goal", func(t *testing.T) {
			t.Run("then the new goal is saved and the diff card closes", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)
				s.post("/goal", url.Values{"kind": {"role"}, "text": {pythonGoal}})
				form := url.Values{
					"kind":   {"role"},
					"text":   {pythonGoal},
					"target": {fmt.Sprintf("%d:3", s.id("Python")), fmt.Sprintf("%d:3", s.id("REST API"))},
				}

				// act
				res := s.post("/goal/apply", form)

				// assert
				if res.code != http.StatusOK || strings.Contains(res.body, "If you change the goal") {
					t.Fatalf("status = %d; want the board without the diff card", res.code)
				}
				mustContain(t, res, `value="`+pythonGoal+`"`, "invented reason for "+pythonGoal)
			})
		})
	})
}

func TestLearnerEditsTheGapInTheBrowser(t *testing.T) {
	t.Run("given a learner on the backend path", func(t *testing.T) {
		t.Run("when they remove API from the gap", func(t *testing.T) {
			t.Run("then API shows as removed and can be put back", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)

				// act
				res := s.post(fmt.Sprintf("/gap/remove/%d", s.id("API")), url.Values{})

				// assert
				mustContain(t, res, "<s>API</s>", `aria-label="Put API back in the gap"`)
			})
		})

		t.Run("when they put a removed skill back", func(t *testing.T) {
			t.Run("then it returns as a prerequisite, not as a skill they added", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)
				s.post(fmt.Sprintf("/gap/remove/%d", s.id("API")), url.Values{})

				// act
				res := s.post(fmt.Sprintf("/gap/restore/%d", s.id("API")), url.Values{})

				// assert
				mustNotContain(t, res, "<s>API</s>", `<span class="small muted">added</span>`)
				mustContain(t, res, `aria-label="Remove API from the gap"`)
			})
		})

		t.Run("when they add Redis to the gap", func(t *testing.T) {
			t.Run("then Redis appears as a skill they added", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)

				// act
				res := s.post("/gap/add", url.Values{"name": {"Redis"}})

				// assert
				mustContain(t, res, `aria-label="Remove Redis from the gap"`, "Added by you")
			})
		})
	})
}

func TestLearnerWorksOnAStep(t *testing.T) {
	t.Run("given a learner on the backend path", func(t *testing.T) {
		t.Run("when they open the API brief", func(t *testing.T) {
			t.Run("then the brief and the evidence form appear", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)

				// act
				res := s.get(fmt.Sprintf("/steps/%d/brief", s.id("API")))

				// assert
				mustContain(t, res, "Ship a bookmarks API with httptest", "brief by claude", "I did this", "Check with agent")
			})
		})

		t.Run("when the agent says their evidence is not enough", func(t *testing.T) {
			t.Run("then the verdict says what is missing", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)
				s.agent.check = app.DoneCheck{Reason: "errors come back as plain text", Missing: []string{"JSON error bodies"}}

				// act
				res := s.post(fmt.Sprintf("/steps/%d/check", s.id("API")), url.Values{"evidence": {"Built a bookmarks API"}})

				// assert
				mustContain(t, res, "Not done yet.", "JSON error bodies")
				mustNotContain(t, res, "Confirm done")
			})
		})

		t.Run("when the agent says the step is done", func(t *testing.T) {
			t.Run("then the verdict offers Confirm done and the step stays open", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)
				s.agent.check = app.DoneCheck{Done: true, Reason: "tests cover every handler"}

				// act
				res := s.post(fmt.Sprintf("/steps/%d/check", s.id("API")), url.Values{"evidence": {"Built a bookmarks API"}})

				// assert
				if res.header.Get("HX-Retarget") != "" {
					t.Fatalf("HX-Retarget = %q; the check must only replace the verdict", res.header.Get("HX-Retarget"))
				}
				mustContain(t, res, fmt.Sprintf(`id="verdict-%d"`, s.id("API")), "Done. tests cover every handler", fmt.Sprintf(`formaction="/steps/%d/done"`, s.id("API")), "Confirm done")
				mustContain(t, s.get("/dashboard"), "0 of 3 steps done")
			})

			t.Run("then pressing Confirm done marks API done", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)
				s.agent.check = app.DoneCheck{Done: true, Reason: "tests cover every handler"}
				verdict := s.post(fmt.Sprintf("/steps/%d/check", s.id("API")), url.Values{"evidence": {"Built a bookmarks API"}})
				confirm := confirmAction(t, verdict)

				// act
				res := s.post(confirm, url.Values{})

				// assert
				mustContain(t, res, "pill-done", "1 of 3 steps done")
			})
		})

		t.Run("when they mark API done themselves", func(t *testing.T) {
			t.Run("then API shows as done and progress moves", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)

				// act
				res := s.post(fmt.Sprintf("/steps/%d/done", s.id("API")), url.Values{})

				// assert
				mustContain(t, res, "pill-done", "1 of 3 steps done")
			})
		})

		t.Run("when they undo a done step", func(t *testing.T) {
			t.Run("then the step is open again", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.setGoal(backendGoal)
				s.post(fmt.Sprintf("/steps/%d/done", s.id("API")), url.Values{})

				// act
				res := s.post(fmt.Sprintf("/steps/%d/undo", s.id("API")), url.Values{})

				// assert
				mustNotContain(t, res, "pill-done")
				mustContain(t, res, "0 of 3 steps done")
			})
		})
	})
}

func TestClientUsesTheJSONAPI(t *testing.T) {
	t.Run("given a client that talks JSON", func(t *testing.T) {
		t.Run("when it sets a skill and a goal and reads the path", func(t *testing.T) {
			t.Run("then the path starts with the prerequisites", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.api(http.MethodPut, "/api/skills", fmt.Sprintf(`{"id":%d,"level":4,"years":6}`, s.id("TypeScript")))
				s.api(http.MethodPost, "/api/goal", `{"kind":"role","text":"`+backendGoal+`"}`)

				// act
				res := s.api(http.MethodGet, "/api/path", "")

				// assert
				var plan app.Plan
				if err := json.Unmarshal([]byte(res.body), &plan); err != nil {
					t.Fatalf("decode %q: %v", res.body, err)
				}
				want := []string{"Golang", "API", "REST API"}
				if len(plan.Path.Steps) != len(want) {
					t.Fatalf("steps = %+v; want %v", plan.Path.Steps, want)
				}
				for i, name := range want {
					if plan.Path.Steps[i].SkillID != s.id(name) {
						t.Fatalf("step %d = %d; want %s", i, plan.Path.Steps[i].SkillID, name)
					}
				}
			})
		})

		t.Run("when it asks whether a step is done and the agent says yes", func(t *testing.T) {
			t.Run("then it gets the verdict and the step stays open", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.api(http.MethodPost, "/api/goal", `{"kind":"role","text":"`+backendGoal+`"}`)
				s.agent.check = app.DoneCheck{Done: true, Reason: "tests cover every handler", Missing: []string{}}

				// act
				res := s.api(http.MethodPost, fmt.Sprintf("/api/steps/%d/check", s.id("API")), `{"evidence":"Built a bookmarks API"}`)

				// assert
				var check app.DoneCheck
				if err := json.Unmarshal([]byte(res.body), &check); err != nil || res.code != http.StatusOK || !check.Done || check.Reason != "tests cover every handler" {
					t.Fatalf("status = %d, body %s; want a done verdict", res.code, res.body)
				}
				mustContain(t, s.api(http.MethodGet, "/api/profile", ""), `"done":null`)
			})
		})

		t.Run("when it sends a request the app refuses", func(t *testing.T) {
			cases := []struct {
				name   string
				method string
				target func(s site) string
				body   func(s site) string
				want   int
			}{
				{"then an unknown skill id is a bad request", http.MethodPut, func(site) string { return "/api/skills" }, func(site) string { return `{"id":999999,"level":3}` }, http.StatusBadRequest},
				{"then marking a skill that is not on the path is a conflict", http.MethodPost, func(s site) string { return fmt.Sprintf("/api/steps/%d/done", s.id("Python")) }, func(site) string { return "" }, http.StatusConflict},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					// arrange
					s := newSite(t, false)
					s.api(http.MethodPost, "/api/goal", `{"kind":"role","text":"`+backendGoal+`"}`)

					// act
					res := s.api(tc.method, tc.target(s), tc.body(s))

					// assert
					var body struct {
						Error string `json:"error"`
					}
					if res.code != tc.want || json.Unmarshal([]byte(res.body), &body) != nil || body.Error == "" {
						t.Fatalf("status = %d, body %s; want %d with an error message", res.code, res.body, tc.want)
					}
				})
			}
		})
	})
}

func TestServerProtectsTheLearner(t *testing.T) {
	t.Run("given the app running on the learner's computer", func(t *testing.T) {
		t.Run("when another website posts a form to it", func(t *testing.T) {
			t.Run("then the request is refused and nothing changes", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				form := url.Values{"name": {"TypeScript"}, "level": {"4"}}
				req := httptest.NewRequest(http.MethodPost, "/skills", strings.NewReader(form.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.Header.Set("Origin", "https://evil.example")
				req.Header.Set("Sec-Fetch-Site", "cross-site")

				// act
				res := s.do(req)

				// assert
				if res.code != http.StatusForbidden {
					t.Fatalf("status = %d; want 403", res.code)
				}
				mustNotContain(t, s.api(http.MethodGet, "/api/profile", ""), "TypeScript", `"level":4`)
			})
		})

		t.Run("when a request names a host that is not this computer", func(t *testing.T) {
			t.Run("then it is refused", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				req := httptest.NewRequest(http.MethodGet, "/api/profile", nil)
				req.Host = "attacker.example:8080"

				// act
				res := s.do(req)

				// assert
				if res.code != http.StatusForbidden {
					t.Fatalf("status = %d; want 403", res.code)
				}
			})
		})

		t.Run("when a form is larger than the limit", func(t *testing.T) {
			t.Run("then it is refused as too large", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				form := url.Values{"text": {strings.Repeat("a", 70<<10)}, "kind": {"role"}}

				// act
				res := s.post("/goal", form)

				// assert
				if res.code != http.StatusRequestEntityTooLarge {
					t.Fatalf("status = %d; want 413", res.code)
				}
			})
		})

		t.Run("when the profile store fails", func(t *testing.T) {
			t.Run("then the page shows an error notice", func(t *testing.T) {
				// arrange
				s := newSite(t, false)
				s.store.broken = errors.New("disk is full")

				// act
				res := s.post(fmt.Sprintf("/steps/%d/done", s.id("API")), url.Values{})

				// assert
				if res.code != http.StatusInternalServerError || res.header.Get("HX-Retarget") != "#notice" {
					t.Fatalf("status = %d, retarget %q; want 500 into #notice", res.code, res.header.Get("HX-Retarget"))
				}
				mustContain(t, res, `id="notice"`, "Something went wrong on the server")
				mustNotContain(t, res, "disk is full")
			})
		})
	})
}
