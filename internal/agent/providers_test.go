package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/diegolanda/learnpath/internal/agent"
	"github.com/diegolanda/learnpath/internal/profile"
)

func fakeCLI(t *testing.T, mode, answer string) (binary, argsFile string) {
	t.Helper()
	binary, err := filepath.Abs(filepath.Join("testdata", "fake-cli"))
	if err != nil {
		t.Fatalf("fake cli path: %v", err)
	}
	argsFile = filepath.Join(t.TempDir(), "args.txt")
	t.Setenv("FAKE_CLI_MODE", mode)
	t.Setenv("FAKE_CLI_ANSWER", answer)
	t.Setenv("FAKE_CLI_ARGS", argsFile)
	return binary, argsFile
}

func readArgs(t *testing.T, file string) []string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
}

func TestClaudeCLIAnswersHeadless(t *testing.T) {
	t.Run("given the signed-in claude CLI", func(t *testing.T) {
		ctx := context.Background()

		t.Run("when it prints a successful JSON result", func(t *testing.T) {
			t.Run("then the result text is returned and the call is headless with no tools", func(t *testing.T) {
				// arrange
				binary, argsFile := fakeCLI(t, "answer", `{"type":"result","is_error":false,"result":"{\"done\":true}"}`)

				// act
				out, err := agent.ClaudeCLI{Binary: binary}.Complete(ctx, "check this step")

				// assert
				if err != nil || out != `{"done":true}` {
					t.Fatalf("Complete = %q, %v; want the result text", out, err)
				}
				want := []string{"-p", "--output-format", "json", "--tools", "", "--no-session-persistence"}
				if got := readArgs(t, argsFile); !slices.Equal(got, want) {
					t.Fatalf("args = %q; want %q", got, want)
				}
			})

			t.Run("then structured output wins over the result text", func(t *testing.T) {
				// arrange
				binary, _ := fakeCLI(t, "answer", `{"is_error":false,"result":"ignored","structured_output":{"done":false}}`)

				// act
				out, err := agent.ClaudeCLI{Binary: binary}.Complete(ctx, "check this step")

				// assert
				if err != nil || out != `{"done":false}` {
					t.Fatalf("Complete = %q, %v; want the structured output", out, err)
				}
			})
		})

		t.Run("when an API key is in the app's environment", func(t *testing.T) {
			t.Run("then the CLI does not receive it, so the learner's subscription pays", func(t *testing.T) {
				// arrange
				binary, _ := fakeCLI(t, "answer", `{"is_error":false,"result":"{}"}`)
				keyFile := filepath.Join(t.TempDir(), "key.txt")
				t.Setenv("FAKE_CLI_KEY", keyFile)
				t.Setenv("ANTHROPIC_API_KEY", "test-key-not-real")

				// act
				_, err := agent.ClaudeCLI{Binary: binary}.Complete(ctx, "check this step")

				// assert
				seen, readErr := os.ReadFile(keyFile)
				if err != nil || readErr != nil || string(seen) != "unset" {
					t.Fatalf("Complete err = %v, key seen by the CLI = %q (%v); want unset", err, seen, readErr)
				}
			})
		})

		t.Run("when the CLI cannot answer", func(t *testing.T) {
			cases := []struct {
				name   string
				mode   string
				answer string
				binary string
				want   error
			}{
				{"then a result marked as an error is a failure", "answer", `{"is_error":true,"result":"Not logged in"}`, "", agent.ErrFailed},
				{"then a non-zero exit is a failure", "fail", "", "", agent.ErrFailed},
				{"then no output is reported as empty", "silent", "", "", agent.ErrEmptyOutput},
				{"then a missing binary is reported as unavailable", "answer", "", "/nonexistent/claude", agent.ErrUnavailable},
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					// arrange
					binary, _ := fakeCLI(t, c.mode, c.answer)
					if c.binary != "" {
						binary = c.binary
					}

					// act
					_, err := agent.ClaudeCLI{Binary: binary}.Complete(ctx, "check this step")

					// assert
					if !errors.Is(err, c.want) {
						t.Fatalf("err = %v; want %v", err, c.want)
					}
				})
			}
		})

		t.Run("when the CLI runs", func(t *testing.T) {
			t.Run("then it works in a new empty directory that is removed afterwards", func(t *testing.T) {
				// arrange
				binary, _ := fakeCLI(t, "answer", `{"is_error":false,"result":"{}"}`)
				pwdFile := filepath.Join(t.TempDir(), "pwd.txt")
				t.Setenv("FAKE_CLI_PWD", pwdFile)

				// act
				_, err := agent.ClaudeCLI{Binary: binary}.Complete(ctx, "check this step")

				// assert
				lines := readArgs(t, pwdFile)
				if err != nil || len(lines) != 2 {
					t.Fatalf("Complete err = %v, pwd record = %q", err, lines)
				}
				dir, entries := lines[0], lines[1]
				if !strings.Contains(filepath.Base(dir), "learnpath-cli-") || entries != "0" {
					t.Fatalf("working dir %q had %s entries; want a new empty learnpath-cli dir", dir, entries)
				}
				if _, statErr := os.Stat(dir); !errors.Is(statErr, os.ErrNotExist) {
					t.Fatalf("working dir %q still exists (stat err %v)", dir, statErr)
				}
			})
		})

		t.Run("when the binary is not installed", func(t *testing.T) {
			t.Run("then the fallback answers at once, without waiting for the timeout", func(t *testing.T) {
				// arrange
				a := newAgentWith(loadCatalog(t), agent.Config{Providers: []agent.Provider{agent.ClaudeCLI{Binary: "/nonexistent/claude"}}, Timeout: 5 * time.Second})
				start := time.Now()

				// act
				got, err := a.ResolveGoal(ctx, profile.GoalStack, "Learn Docker")

				// assert
				if err != nil || !hasWarning(got.Outcome, "claude: provider is not available") {
					t.Fatalf("ResolveGoal = %+v, %v; want an unavailable warning", got.Outcome, err)
				}
				if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
					t.Fatalf("took %s; a missing binary must not wait", elapsed)
				}
			})
		})

		t.Run("when the CLI hangs past the timeout", func(t *testing.T) {
			t.Run("then the process is stopped and the fallback answers", func(t *testing.T) {
				// arrange
				binary, _ := fakeCLI(t, "hang", "")
				a := newAgent(loadCatalog(t), agent.ClaudeCLI{Binary: binary})

				// act
				got, err := a.ResolveGoal(ctx, profile.GoalStack, "Learn Docker")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if !got.Degraded || !hasWarning(got.Outcome, "claude: provider timed out") {
					t.Fatalf("outcome = %+v; want a degraded answer after a timeout", got.Outcome)
				}
			})
		})
	})
}

func TestCodexCLIAnswersHeadless(t *testing.T) {
	t.Run("given the signed-in codex CLI", func(t *testing.T) {
		t.Run("when it writes its last message to the answer file", func(t *testing.T) {
			t.Run("then that message is returned and codex ran read-only with the prompt on stdin", func(t *testing.T) {
				// arrange
				binary, argsFile := fakeCLI(t, "answer", `{"done":true}`)

				// act
				out, err := agent.CodexCLI{Binary: binary}.Complete(context.Background(), "check this step")

				// assert
				if err != nil || out != `{"done":true}` {
					t.Fatalf("Complete = %q, %v; want the answer file content", out, err)
				}
				args := readArgs(t, argsFile)
				for _, want := range []string{"exec", "--ephemeral", "read-only", "-o"} {
					if !slices.Contains(args, want) {
						t.Fatalf("args = %q; want %q", args, want)
					}
				}
				if args[len(args)-1] != "-" {
					t.Fatalf("args = %q; the prompt must come from stdin", args)
				}
			})
		})
	})
}

func TestCodexCLIWithoutAnAnswerFile(t *testing.T) {
	t.Run("given a codex CLI that exits without writing its answer file", func(t *testing.T) {
		t.Run("when it is called", func(t *testing.T) {
			t.Run("then the output is reported as empty", func(t *testing.T) {
				// arrange
				binary, _ := fakeCLI(t, "silent", "")

				// act
				_, err := agent.CodexCLI{Binary: binary}.Complete(context.Background(), "check this step")

				// assert
				if !errors.Is(err, agent.ErrEmptyOutput) {
					t.Fatalf("err = %v; want ErrEmptyOutput", err)
				}
			})
		})
	})
}

func TestOperatorChoosesTheAPIModel(t *testing.T) {
	t.Run("given the api mode and a key in the environment", func(t *testing.T) {
		cases := []struct {
			name  string
			model string
			want  string
		}{
			{"then LEARNPATH_API_MODEL sets the model", "claude-sonnet-5-5", "claude-sonnet-5-5"},
			{"then the default model is used when it is unset", "", agent.DefaultAPIModel},
		}

		t.Run("when the providers are built", func(t *testing.T) {
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					// arrange
					env := map[string]string{"ANTHROPIC_API_KEY": "test-key-not-real", "LEARNPATH_API_MODEL": c.model}
					setup := agent.SetupFromEnv(agent.ModeAPI, func(k string) string { return env[k] })

					// act
					providers := agent.Providers(setup)

					// assert
					if len(providers) != 1 {
						t.Fatalf("providers = %v; want one API provider", providers)
					}
					api, ok := providers[0].(agent.AnthropicAPI)
					if !ok || !strings.Contains(api.String(), `Model: "`+c.want+`"`) || api.Key != env["ANTHROPIC_API_KEY"] {
						t.Fatalf("provider = %v; want the API provider with model %q", providers[0], c.want)
					}
				})
			}
		})
	})
}

func TestAnthropicAPIAnswersWithTheKeyFromTheEnvironment(t *testing.T) {
	t.Run("given an API key and a Messages endpoint", func(t *testing.T) {
		const key = "test-key-not-real"

		t.Run("when the API answers", func(t *testing.T) {
			t.Run("then the text blocks are returned and the key goes only in its header", func(t *testing.T) {
				// arrange
				var gotKey, gotVersion string
				var body map[string]any
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					gotKey, gotVersion = r.Header.Get("x-api-key"), r.Header.Get("anthropic-version")
					raw, _ := io.ReadAll(r.Body)
					_ = json.Unmarshal(raw, &body)
					_, _ = io.WriteString(w, `{"stop_reason":"end_turn","content":[{"type":"text","text":"{\"done\":true}"}]}`)
				}))
				defer server.Close()

				// act
				out, err := agent.AnthropicAPI{Key: key, BaseURL: server.URL}.Complete(context.Background(), "check this step")

				// assert
				if err != nil || out != `{"done":true}` {
					t.Fatalf("Complete = %q, %v; want the text block", out, err)
				}
				if gotKey != key || gotVersion == "" || body["model"] != agent.DefaultAPIModel {
					t.Fatalf("key %q, version %q, body %v; want key header, version and default model", gotKey, gotVersion, body)
				}
			})
		})

		t.Run("when the API fails or declines", func(t *testing.T) {
			cases := []struct {
				name   string
				status int
				body   string
			}{
				{"then a server error is a failure without the key in it", http.StatusInternalServerError, `{"error":{"message":"overloaded"}}`},
				{"then a refusal is a failure", http.StatusOK, `{"stop_reason":"refusal","content":[]}`},
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					// arrange
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						w.WriteHeader(c.status)
						_, _ = io.WriteString(w, c.body)
					}))
					defer server.Close()

					// act
					_, err := agent.AnthropicAPI{Key: key, BaseURL: server.URL}.Complete(context.Background(), "x")

					// assert
					if !errors.Is(err, agent.ErrFailed) || strings.Contains(err.Error(), key) {
						t.Fatalf("err = %v; want ErrFailed without the key", err)
					}
				})
			}
		})

		t.Run("when no key is set", func(t *testing.T) {
			t.Run("then the provider is unavailable", func(t *testing.T) {
				// arrange
				api := agent.AnthropicAPI{}

				// act
				_, err := api.Complete(context.Background(), "x")

				// assert
				if !errors.Is(err, agent.ErrUnavailable) {
					t.Fatalf("err = %v; want ErrUnavailable", err)
				}
			})
		})
	})
}

func TestPresenterForcesTheFallbackInTheDemo(t *testing.T) {
	t.Run("given the auto mode", func(t *testing.T) {
		graph := loadCatalog(t)

		t.Run("when the LLM failure is forced", func(t *testing.T) {
			t.Run("then every provider fails in order and the fallback answers", func(t *testing.T) {
				// arrange
				providers := agent.Providers(agent.Setup{Mode: agent.ModeAuto, ForceFail: true})
				a := newAgent(graph, providers...)

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Docker")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if len(got.Warnings) != 3 || !got.Degraded || !hasWarning(got.Outcome, "api: LLM failure forced") {
					t.Fatalf("outcome = %+v; want three forced failures and a degraded answer", got.Outcome)
				}
			})
		})

		t.Run("when no CLI is installed and no key is set", func(t *testing.T) {
			t.Run("then the chain is empty and the fallback says so", func(t *testing.T) {
				// arrange
				providers := agent.Providers(agent.Setup{Mode: agent.ModeAuto, Installed: func(string) bool { return false }})
				a := newAgent(graph, providers...)

				// act
				got, err := a.ResolveGoal(context.Background(), profile.GoalStack, "Learn Docker")

				// assert
				if err != nil {
					t.Fatalf("ResolveGoal: %v", err)
				}
				if len(providers) != 0 || !hasWarning(got.Outcome, "no LLM provider is turned on") {
					t.Fatalf("providers = %d, outcome = %+v; want none and a warning", len(providers), got.Outcome)
				}
			})
		})
	})

	t.Run("given an unknown --llm value", func(t *testing.T) {
		t.Run("when it is parsed", func(t *testing.T) {
			t.Run("then it is rejected", func(t *testing.T) {
				// arrange
				value := "gpt"

				// act
				_, err := agent.ParseMode(value)

				// assert
				if err == nil {
					t.Fatal("ParseMode accepted an unknown mode")
				}
			})
		})
	})
}
