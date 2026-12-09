package github_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/diegolanda/learnpath/internal/app"
	"github.com/diegolanda/learnpath/internal/evidence"
	"github.com/diegolanda/learnpath/internal/ingest/github"
	"github.com/diegolanda/learnpath/internal/profile"
)

func TestLearnerImportsGitHubProfile(t *testing.T) {
	t.Run("given a learner with public repos on GitHub", func(t *testing.T) {
		t.Run("when the learner imports by username", func(t *testing.T) {
			t.Run("then languages, manifests and packages become GitHub evidence", func(t *testing.T) {
				// arrange
				im := importer(t, newFakeGitHub(t).client(), github.Options{})

				// act
				signals := fetch(t, im, fixtureUser)

				// assert
				want := map[string]profile.Level{
					"Golang": profile.LevelIndependent, "TypeScript": profile.LevelGuided, "CSS": profile.LevelGuided,
					"React.js": profile.LevelGuided, "Next.js": profile.LevelGuided, "Express.js": profile.LevelGuided,
					"Jest": profile.LevelGuided, "Docker": profile.LevelGuided, "GitHub Actions": profile.LevelGuided,
					"Terraform": profile.LevelGuided, "PostgreSQL": profile.LevelGuided, "Python": profile.LevelGuided,
					"Pandas": profile.LevelGuided, "FastAPI": profile.LevelGuided, "Machine Learning": profile.LevelGuided,
				}
				for name, level := range want {
					item, ok := itemFor(t, signals, name)
					if !ok || item.Level != level || item.Source != evidence.SourceGitHub {
						t.Errorf("%s = %+v, found %v; want GitHub evidence at level %d", name, item, ok, level)
					}
				}
				for _, name := range []string{"Bash", "Kotlin"} {
					if item, ok := itemFor(t, signals, name); ok {
						t.Errorf("%s = %+v; want no evidence", name, item)
					}
				}
			})

			t.Run("then the evidence names the repos and the years from repo creation to last push", func(t *testing.T) {
				// arrange
				im := importer(t, newFakeGitHub(t).client(), github.Options{})

				// act
				signals := fetch(t, im, fixtureUser)

				// assert
				golang, _ := itemFor(t, signals, "Golang")
				if golang.Years != 2.5 || golang.Note != "Used in 3 of 6 public repos: svc-go, go-cli, go-tools" {
					t.Fatalf("Golang = %+v; want 2.5 years and the three Go repos", golang)
				}
			})

			t.Run("then forks and private repos are not read", func(t *testing.T) {
				// arrange
				fake := newFakeGitHub(t)
				im := importer(t, fake.client(), github.Options{})

				// act
				signals := fetch(t, im, fixtureUser)

				// assert
				if signals.Repos != 6 {
					t.Errorf("Repos = %d; want 6 (the empty repo has no files)", signals.Repos)
				}
				for _, r := range fake.seen() {
					if strings.Contains(r.uri, "forked-lib") || strings.Contains(r.uri, "client-portal") || r.uri == "/user" {
						t.Errorf("request %s; want no fork, no private repo and no signed-in user", r.uri)
					}
				}
			})

			t.Run("then every request is a GET without a token", func(t *testing.T) {
				// arrange
				fake := newFakeGitHub(t)
				im := importer(t, fake.client(), github.Options{})

				// act
				fetch(t, im, fixtureUser)

				// assert
				for _, r := range fake.seen() {
					if r.method != http.MethodGet || r.authorization != "" {
						t.Errorf("request %s %s with authorization %q; want GET with none", r.method, r.uri, r.authorization)
					}
				}
			})

			t.Run("then tests, commit rate and commit style are measured without vendored files", func(t *testing.T) {
				// arrange
				im := importer(t, newFakeGitHub(t).client(), github.Options{})

				// act
				signals := fetch(t, im, fixtureUser)

				// assert
				if signals.TestFileRatio != 0.31 {
					t.Errorf("TestFileRatio = %v; want 0.31 (4 test files of 13 code files)", signals.TestFileRatio)
				}
				if signals.CommitsPerWeek <= 0 {
					t.Errorf("CommitsPerWeek = %v; want more than 0", signals.CommitsPerWeek)
				}
				notes := strings.Join(signals.Notes, "\n")
				for _, part := range []string{"Test files: 4 of 13 code files.", "Commit messages: 10 read, 50% use Conventional Commits", `"feat: add store"`} {
					if !strings.Contains(notes, part) {
						t.Errorf("notes = %q; want %q", notes, part)
					}
				}
			})

			t.Run("then an empty repo is a warning, not a failure", func(t *testing.T) {
				// arrange
				im := importer(t, newFakeGitHub(t).client(), github.Options{})

				// act
				signals := fetch(t, im, fixtureUser)

				// assert
				if !slices.Contains(signals.Warnings, "empty-repo: the repo is empty.") {
					t.Fatalf("Warnings = %q; want the empty repo", signals.Warnings)
				}
			})
		})
	})

	t.Run("given a learner who opts in to private repos and is signed in as that user", func(t *testing.T) {
		t.Run("when the learner imports", func(t *testing.T) {
			t.Run("then private repos are read too", func(t *testing.T) {
				// arrange
				im := importer(t, newFakeGitHub(t).client(), github.Options{Private: true})

				// act
				signals := fetch(t, im, fixtureUser)

				// assert
				kotlin, ok := itemFor(t, signals, "Kotlin")
				if !ok || !strings.Contains(kotlin.Note, "client-portal") || signals.Repos != 7 {
					t.Fatalf("Kotlin = %+v, %v, repos %d; want the private repo read", kotlin, ok, signals.Repos)
				}
			})
		})
	})

	t.Run("given a learner who opts in to private repos without being signed in", func(t *testing.T) {
		t.Run("when the learner imports", func(t *testing.T) {
			t.Run("then only public repos are read and a warning says why", func(t *testing.T) {
				// arrange
				fake := newFakeGitHub(t)
				delete(fake.answers, "/user")
				im := importer(t, fake.client(), github.Options{Private: true})

				// act
				signals := fetch(t, im, fixtureUser)

				// assert
				if _, ok := itemFor(t, signals, "Kotlin"); ok || len(signals.Warnings) == 0 || !strings.Contains(signals.Warnings[0], "Only public repos") {
					t.Fatalf("warnings = %q; want public repos only, with a warning", signals.Warnings)
				}
			})
		})
	})

	t.Run("given the demo", func(t *testing.T) {
		t.Run("when the demo learner imports", func(t *testing.T) {
			t.Run("then canned answers give evidence without the network", func(t *testing.T) {
				// arrange
				client, err := github.NewDemoClient()
				if err != nil {
					t.Fatalf("NewDemoClient: %v", err)
				}
				im := importer(t, client, github.Options{})

				// act
				signals := fetch(t, im, github.DemoUsername)

				// assert
				for _, name := range []string{"Golang", "React.js", "Express.js", "Jest", "Docker"} {
					if _, ok := itemFor(t, signals, name); !ok {
						t.Errorf("%s missing from the demo evidence", name)
					}
				}
				if signals.Repos != 4 || signals.TestFileRatio < 0.2 {
					t.Errorf("repos %d, test ratio %v; want 4 repos and a test habit", signals.Repos, signals.TestFileRatio)
				}
			})
		})
	})

	t.Run("given the signed-in gh CLI", func(t *testing.T) {
		ctx := context.Background()

		t.Run("when the app starts", func(t *testing.T) {
			t.Run("then it reads GitHub through gh", func(t *testing.T) {
				// arrange
				gh := newFakeGH(t, "ok", "", "")

				// act
				client := github.Choose(ctx, github.GHClient{Binary: gh.binary})

				// assert
				if client.Name() != "gh CLI" {
					t.Fatalf("client = %s; want gh CLI", client.Name())
				}
			})
		})

		t.Run("when a path is read", func(t *testing.T) {
			t.Run("then gh runs a GET from an empty directory and returns the body", func(t *testing.T) {
				// arrange
				gh := newFakeGH(t, "ok", `{"login":"lena-test"}`, "")

				// act
				body, err := github.GHClient{Binary: gh.binary}.Get(ctx, "/user")

				// assert
				if err != nil || string(body) != `{"login":"lena-test"}` {
					t.Fatalf("Get = %q, %v; want the body", body, err)
				}
				want := []string{"api", "--method", "GET", "-H", "Accept: application/vnd.github+json", "/user"}
				if got := readLines(t, gh.argsFile); !slices.Equal(got, want) {
					t.Errorf("args = %q; want %q", got, want)
				}
				if pwd := readLines(t, gh.pwdFile); len(pwd) != 2 || pwd[1] != "0" || !strings.Contains(pwd[0], "learnpath-gh-") {
					t.Errorf("working directory = %q; want a new empty temp directory", pwd)
				}
			})
		})
	})
}

func TestLearnerImportsWhenGitHubIsUnreachable(t *testing.T) {
	t.Run("given GitHub cannot be reached", func(t *testing.T) {
		t.Run("when the learner imports", func(t *testing.T) {
			t.Run("then the import fails as unreachable", func(t *testing.T) {
				// arrange
				fake := newFakeGitHub(t)
				client := fake.client()
				fake.server.Close()
				im := importer(t, client, github.Options{})

				// act
				_, err := im.Fetch(context.Background(), fixtureUser)

				// assert
				if !errors.Is(err, app.ErrGitHubUnreachable) {
					t.Fatalf("Fetch error = %v; want ErrGitHubUnreachable", err)
				}
			})
		})
	})

	t.Run("given GitHub answers with an error", func(t *testing.T) {
		cases := []struct {
			name   string
			path   string
			status int
			header http.Header
			user   string
			want   error
		}{
			{name: "the user does not exist", path: "/users/", status: http.StatusNotFound, user: "nobody-here", want: app.ErrGitHubUserNotFound},
			{name: "the rate limit is reached on the repo list", path: "/users/", status: http.StatusForbidden, header: http.Header{"X-Ratelimit-Remaining": {"0"}}, user: fixtureUser, want: app.ErrGitHubRateLimited},
			{name: "the rate limit is reached part way through", path: "/commits", status: http.StatusTooManyRequests, user: fixtureUser, want: app.ErrGitHubRateLimited},
			{name: "GitHub has a server error", path: "/users/", status: http.StatusBadGateway, user: fixtureUser, want: app.ErrGitHubUnreachable},
		}
		for _, tc := range cases {
			t.Run("when "+tc.name, func(t *testing.T) {
				t.Run("then the import fails with a reason the learner can act on", func(t *testing.T) {
					// arrange
					fake := newFakeGitHub(t)
					fake.failWith(tc.path, tc.status, tc.header)
					im := importer(t, fake.client(), github.Options{})

					// act
					_, err := im.Fetch(context.Background(), tc.user)

					// assert
					if !errors.Is(err, tc.want) {
						t.Fatalf("Fetch error = %v; want %v", err, tc.want)
					}
				})
			})
		}
	})

	t.Run("given a username that is not a GitHub username", func(t *testing.T) {
		t.Run("when the learner imports", func(t *testing.T) {
			t.Run("then the import is refused before any request", func(t *testing.T) {
				// arrange
				fake := newFakeGitHub(t)
				im := importer(t, fake.client(), github.Options{})

				// act
				_, err := im.Fetch(context.Background(), "../repos/x")

				// assert
				if !errors.Is(err, app.ErrInvalidGitHubUsername) || len(fake.seen()) != 0 {
					t.Fatalf("Fetch error = %v after %d requests; want ErrInvalidGitHubUsername and none", err, len(fake.seen()))
				}
			})
		})
	})

	t.Run("given gh is not signed in", func(t *testing.T) {
		t.Run("when the app starts", func(t *testing.T) {
			t.Run("then it reads GitHub through the public API", func(t *testing.T) {
				// arrange
				gh := newFakeGH(t, "no", "", "")

				// act
				client := github.Choose(context.Background(), github.GHClient{Binary: gh.binary})

				// assert
				if client.Name() != "public API" {
					t.Fatalf("client = %s; want public API", client.Name())
				}
			})
		})
	})

	t.Run("given gh is not installed", func(t *testing.T) {
		t.Run("when the app starts", func(t *testing.T) {
			t.Run("then it reads GitHub through the public API", func(t *testing.T) {
				// arrange
				gh := github.GHClient{Binary: "learnpath-no-such-gh"}

				// act
				client := github.Choose(context.Background(), gh)

				// assert
				if client.Name() != "public API" {
					t.Fatalf("client = %s; want public API", client.Name())
				}
			})
		})
	})

	t.Run("given gh reports that the user does not exist", func(t *testing.T) {
		t.Run("when the learner imports through gh", func(t *testing.T) {
			t.Run("then the import fails as user not found", func(t *testing.T) {
				// arrange
				gh := newFakeGH(t, "ok", "", "gh: Not Found (HTTP 404)")
				im := importer(t, github.GHClient{Binary: gh.binary}, github.Options{})

				// act
				_, err := im.Fetch(context.Background(), "nobody-here")

				// assert
				if !errors.Is(err, app.ErrGitHubUserNotFound) {
					t.Fatalf("Fetch error = %v; want ErrGitHubUserNotFound", err)
				}
			})
		})
	})
}
