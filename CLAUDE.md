# learnpath — Go learning-path service

Hackathon entry for "Go beyond your stack". Stack: **Go 1.27** (home stack TypeScript → Go is the  
medium tier). 

## Product

A learner builds their profile from evidence they already have, then gets a gap analysis, an
ordered path and progress tracking toward a goal (a role, a project or a new stack).

| Capability | Package | Must |
|---|---|---|
| Skill profile | `profile`, `evidence`, `ingest/*` | skills with level 0–5, years, a goal; built from LinkedIn export, resume and GitHub, confirmed by the user |
| Gap analysis | `gap` | missing skills from `skills.json`; user can add/remove skills |
| Learning path | `path` | prerequisites first |
| Progress check | `path` | done / next / what changes when the path changes (diff) |
| Agent feature | `agent` | goal → skills, evidence → levels + working style, step briefs tailored to that style, "is this step done?" — with a visible fallback |

## Profile sources

All sources produce `evidence.Item{Source, SkillID, Level, Years, Note}`. Evidence becomes a
**proposal**; the user accepts or edits each skill before it reaches the profile. Raw imports are
never persisted — only accepted skills are.

- **LinkedIn** — the open API only returns name, headline, photo and email, so we import the
  member's own **data export ZIP** (`Skills.csv`, `Positions.csv`, `Profile.csv`) with
  `archive/zip` + `encoding/csv`. No OAuth, no scraping.
- **Resume** — paste or upload Markdown or text (no PDF, see D16). Text is matched against the graph deterministically;
  the agent extracts levels and years on top.
- **GitHub (read-only)** — by username. Use the user's signed-in `gh` CLI when available
  (`gh api`, GET only), otherwise the public REST API unauthenticated. Never store a token.
  Signals: languages per repo, manifests (`go.mod`, `package.json` deps, `requirements.txt`,
  `Dockerfile`, `.github/workflows`, `*.tf`), test-file ratio, commit message style, cadence.
  Skills come from deterministic mapping; the agent turns the signals into a `WorkingStyle`
  (how they learn and ship) that shapes step briefs and practice tasks.

## Architecture — enforced by `arch.json` + `tools/lint`

```
cmd/learnpath            wiring only: flags, config, build adapters, start server, graceful shutdown
internal/skills          domain   graph from embedded skills.json; Ancestors, Children, FindByName
internal/profile         domain   Profile, Goal, Target, Overrides, Done
internal/evidence        domain   evidence items, merge into a proposal
internal/gap             domain   Analyze
internal/path            domain   Build, Summarize (progress), Diff
internal/app             use cases + ports (interfaces it needs: Store, LLM, sources)
internal/agent           adapter  LLM providers, chain, prompts, validation
internal/store           adapter  JSON file store
internal/ingest/linkedin adapter  data export ZIP
internal/ingest/resume   adapter  text / Markdown
internal/ingest/github   adapter  gh CLI or public REST, read-only
internal/web             delivery net/http + html/template + htmx; talks only to app
```

- Domain packages: no I/O, no `os`, no `net`, no logging, no LLM. Pure functions over values.
- `app` owns the interfaces (ports); adapters implement them; `cmd` wires them. `app` never imports
  an adapter. `web` never imports an adapter.
- A new package or third-party import must be added to `arch.json` → that is a decision; log it.
- `skills.json` lives in `internal/skills/` (go:embed cannot reach parent dirs).

## Domain rules

- `skills.json` is a tree `{id, name, parent_id}`, max depth 2. **Parent = prerequisite.**
- Goal resolves to `[]Target{SkillID, Level}` (default level 3). Ancestors are needed at level 2.
- Levels use one scale, `profile.Scale()` with `Level.Describe()` (0 None … 5 Expert). Agent prompts
  and ingest adapters must build their level text from `Describe()`. Never restate the scale by hand.
- The `app` use case that accepts a proposal or sets a goal must reject skill ids and goal targets
  that are not in the skills catalog. `profile.Validate` cannot do this, because `profile` has no graph.
- Gap = targets + ancestors where profile level < required, then overrides: `Removed` never comes
  back on recompute, `Added` always appears.
- Path = topological order, ancestors first, stable tie-break (hours, then id).
- Progress: `Next` = first not-done step with no unfinished prerequisite. Changing goal or overrides
  computes `Diff{Kept, Added, Dropped, DoneCarried, DoneUnused, HoursBefore, HoursAfter}` and shows it
  before applying.

## Agent — provider chain

```go
type Provider interface {
    Name() string
    Complete(ctx context.Context, prompt string) (string, error)
}
```

Tried in order, each call under `context.WithTimeout` (45s):
1. `ClaudeCLI` — the user's signed-in `claude` CLI, headless, prompt on stdin, JSON out. Their
   subscription; the app never sees a key. Check `claude --help` for the real flags first.
2. `CodexCLI` — same with `codex exec`.
3. `AnthropicAPI` — only when `ANTHROPIC_API_KEY` is in the environment. Never stored or logged.
4. `Fallback` — deterministic rules. Always answers.

The LLM **proposes**, Go **validates**: output must be JSON matching the expected struct; unknown
skill ids are dropped with a warning; one repair retry, then the next provider. Every result carries
`Source`, `Degraded`, `Warnings`; the UI shows a source badge and a banner when degraded.
`--llm=off|auto|claude|codex|api` and `LEARNPATH_FAIL_LLM=1` force the failure path for the demo.

## Code style

- **No comments in Go code.** Intent lives in names, types and small functions. The only allowed
  comment forms are `//go:` directives and the `// arrange` / `// act` / `// assert` markers in tests.
  `tools/lint` fails the commit otherwise. If something needs explaining, rename or extract.
- Idiomatic Go: stdlib first; errors returned and wrapped `fmt.Errorf("load profile: %w", err)`;
  sentinel errors + `errors.Is`; `context.Context` first on anything doing I/O or LLM calls;
  small interfaces declared where consumed; accept interfaces, return structs; `log/slog`;
  no panics outside `main`; no `utils`/`common`/`helpers` packages.

## Tests — user-flow, black-box, AAA

- Test files use the external package (`package gap_test`) and drive the public API the way a
  user flow does. `_internal_test.go` is the only escape hatch and should stay rare.
- Top-level test = one user flow, named like `TestLearnerSwitchesGoalMidPath`.
- Structure with nested `t.Run` as describe/it: `"given …"` → `"when …"` → `"then …"`.
- Every leaf subtest has `// arrange`, `// act`, `// assert` blocks, in order, separated by blank lines.
- Table-driven is fine: the loop body's `t.Run` is the leaf and carries the markers.
- One flow test per planned behavior. No exhaustive edge-case tables unless the case is in the demo.
- Fakes over mocks (a `fakeProvider` with scripted responses and errors). `httptest` for web.
- Agent tests must cover: timeout, missing binary, non-zero exit, empty output, invalid JSON,
  unknown skill ids, repair retry succeeds, all providers fail → fallback with `Degraded`.
- Fixtures are invented and live in `testdata/`. No real resume, export or client data.

## Deterministic layer (do not bypass)

| When | What runs |
|---|---|
| Session start | git `core.hooksPath=.githooks`, reminder of the gates |
| Before any Bash | blocks `--no-verify`, `--amend`, force-push, rebase/reset --hard, hook changes, reading `.env` |
| After each Go edit | `gofmt -w`, then lint findings for that file are returned to you |
| End of your turn | build, vet, lint, tests, work-log structure must pass |
| git pre-commit | sensitive files, secret patterns, gofmt, vet, lint, tests, work log |
| git commit-msg | `Decision: Dn` trailers valid and present for newly logged decisions |

When a gate fails, fix the cause. Hooks and `.githooks/` are not yours to edit; ask the user.

## Work log

Use the **worklog** skill for every real decision and before every commit.

## Rules

- **Never keep a secret.** No keys, tokens, `.env`, exports or resumes in the repo or stored data.
- No client code or client data anywhere, including examples and the demo.
- Small commits; never squash, rebase, amend or force-push. Propose the commit message, wait for
  the user to say commit.
- After each stage: split commits by concern, then run [link-commits.sh](http://link-commits.sh)

## Commands

```
go run ./cmd/learnpath --demo          # http://localhost:8080
go run ./cmd/learnpath --llm=off       # force the fallback
go test ./...
go run ./tools/lint                    # comments, test shape, architecture
.claude/skills/worklog/scripts/check.sh --final
```
