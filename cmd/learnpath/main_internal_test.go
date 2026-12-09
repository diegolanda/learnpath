package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diegolanda/learnpath/internal/skills"
)

func noEnv(string) string { return "" }

func typescriptYears(t *testing.T) string {
	t.Helper()
	graph, err := skills.Load()
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	ts, ok := graph.FindByName("TypeScript")
	if !ok {
		t.Fatalf("TypeScript not in catalog")
	}
	return fmt.Sprintf(`id="years-%d" name="years" type="number" min="0" step="0.5" value="6"`, ts.ID)
}

func failEnv(key string) string {
	if key == "LEARNPATH_FAIL_LLM" {
		return "1"
	}
	return ""
}

type started struct {
	addr string
	done chan error
	stop context.CancelFunc
}

func start(t *testing.T, args []string, getenv func(string) string) started {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	addrs := make(chan string, 1)
	s := started{done: make(chan error, 2), stop: cancel}
	go func() {
		s.done <- run(ctx, args, getenv, io.Discard, func(addr string) { addrs <- addr })
	}()
	select {
	case s.addr = <-addrs:
	case err := <-s.done:
		cancel()
		t.Fatalf("run ended before it was ready: %v", err)
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatalf("server did not start")
	}
	t.Cleanup(func() {
		cancel()
		<-s.done
	})
	return s
}

func fetch(t *testing.T, url string) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read %s: %v", url, err)
	}
	return string(body)
}

func TestLearnerStartsTheDemo(t *testing.T) {
	t.Run("given the app started with --demo and a forced LLM failure", func(t *testing.T) {
		args := func(t *testing.T) []string {
			return []string{"--demo", "--addr", "127.0.0.1:0", "--llm", "auto", "--data", filepath.Join(t.TempDir(), "profiles.json")}
		}

		t.Run("when the learner opens the page", func(t *testing.T) {
			t.Run("then the wizard starts at step 1 and step 2 holds the invented TypeScript profile", func(t *testing.T) {
				// arrange
				s := start(t, args(t), failEnv)

				// act
				first := fetch(t, "http://"+s.addr+"/")
				page := fetch(t, "http://"+s.addr+"/setup/evidence")

				// assert
				if !strings.Contains(first, "Connect your AI") {
					t.Fatalf("the first page is not step 1")
				}
				typescript := typescriptYears(t)
				for _, want := range []string{"invented demo profile", typescript, "LLM: claude · not used yet"} {
					if !strings.Contains(page, want) {
						t.Fatalf("page does not contain %q", want)
					}
				}
			})
		})

		t.Run("when the learner imports the demo GitHub user", func(t *testing.T) {
			t.Run("then the canned repos give a proposal without the network, marked as rule-based", func(t *testing.T) {
				// arrange
				s := start(t, args(t), failEnv)
				form := url.Values{"username": {"ana-rojas-demo"}}
				req, err := http.NewRequest(http.MethodPost, "http://"+s.addr+"/import/github", strings.NewReader(form.Encode()))
				if err != nil {
					t.Fatalf("request: %v", err)
				}
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.Header.Set("Referer", "http://"+s.addr+"/setup/evidence")

				// act
				res, err := http.DefaultClient.Do(req)

				// assert
				if err != nil {
					t.Fatalf("post: %v", err)
				}
				defer res.Body.Close()
				body, err := io.ReadAll(res.Body)
				if err != nil {
					t.Fatalf("read: %v", err)
				}
				for _, want := range []string{"Import from GitHub · ana-rojas-demo", "4 repos read · levels from rules", "via demo data", "Keep this working style:"} {
					if !strings.Contains(string(body), want) {
						t.Fatalf("page does not contain %q", want)
					}
				}
			})
		})

		t.Run("when the learner imports the demo resume and every LLM fails", func(t *testing.T) {
			t.Run("then the proposal holds the skill names the resume matches, with the rule-based banner", func(t *testing.T) {
				// arrange
				s := start(t, args(t), failEnv)

				// act
				res, err := http.PostForm("http://"+s.addr+"/import/resume/demo", url.Values{})

				// assert
				if err != nil {
					t.Fatalf("post: %v", err)
				}
				defer res.Body.Close()
				body, err := io.ReadAll(res.Body)
				if err != nil {
					t.Fatalf("read: %v", err)
				}
				page := string(body)
				for _, want := range []string{"Import from your resume", "skill names only, no agent levels", "Resume: Named in the resume", "The LLM is unavailable"} {
					if !strings.Contains(page, want) {
						t.Fatalf("page does not contain %q", want)
					}
				}
				for _, absent := range []string{"Keep this working style:", "source-Agent"} {
					if strings.Contains(page, absent) {
						t.Fatalf("page contains %q; want name matches only", absent)
					}
				}
			})
		})

		t.Run("when the idle process is asked to stop", func(t *testing.T) {
			t.Run("then the server shuts down cleanly", func(t *testing.T) {
				// arrange
				s := start(t, args(t), noEnv)

				// act
				s.stop()

				// assert
				select {
				case err := <-s.done:
					s.done <- err
					if err != nil {
						t.Fatalf("run = %v; want a clean shutdown", err)
					}
				case <-time.After(shutdownGrace + time.Second):
					t.Fatalf("server did not stop")
				}
			})
		})
	})

	t.Run("given an unknown --llm value", func(t *testing.T) {
		t.Run("when the app starts", func(t *testing.T) {
			t.Run("then it refuses to start", func(t *testing.T) {
				// arrange
				args := []string{"--llm", "gpt", "--data", filepath.Join(t.TempDir(), "profiles.json")}

				// act
				err := run(context.Background(), args, noEnv, io.Discard, nil)

				// assert
				if !errors.Is(err, errUsage) || !strings.Contains(err.Error(), "want off, auto, claude, codex or api") {
					t.Fatalf("err = %v; want the llm mode usage error", err)
				}
			})
		})
	})

	t.Run("given the --help flag", func(t *testing.T) {
		t.Run("when the app starts", func(t *testing.T) {
			t.Run("then it prints the flags and stops without an error exit", func(t *testing.T) {
				// arrange
				var out strings.Builder

				// act
				err := run(context.Background(), []string{"--help"}, noEnv, &out, nil)

				// assert
				if !errors.Is(err, flag.ErrHelp) || !strings.Contains(out.String(), "-demo") {
					t.Fatalf("err = %v, output %q; want flag.ErrHelp and the flag list", err, out.String())
				}
			})
		})
	})
}
