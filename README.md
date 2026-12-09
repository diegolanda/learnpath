# learnpath

learnpath builds a learner's skill profile from evidence they already have: GitHub repos, a LinkedIn data export and a resume. The learner confirms each skill. Then learnpath shows the gap to a goal, an ordered learning path and progress along that path.

## Stack

- Go 1.27, with the standard library only. `go.mod` sets `go 1.27.5`. With an older `go` command and the default `GOTOOLCHAIN=auto`, Go downloads 1.27.5 itself.
- `net/http` and `html/template` render the page. htmx swaps page fragments. htmx is one vendored file that the binary embeds and serves.
- Profiles are stored in one JSON file.
- No database, no Node.js toolchain and no third-party Go modules.

## Run locally

```sh
go run ./cmd/learnpath --demo
```

Open http://127.0.0.1:8080.

`--demo` starts an invented learner, "Ana Rojas · invented demo profile", with an empty profile: no skills, no goal and no working style. The profile is reset on every start. The import cards offer invented data: the GitHub user `ana-rojas-demo`, "Use the invented demo export" and "Use the invented demo resume". The demo imports make no network calls.

Without `--demo`, the app starts with an empty profile.

`/` opens a setup wizard at the first unfinished step:

1. **Connect your AI** (`/setup/ai`): shows whether the `claude` CLI and the `codex` CLI are found and whether `ANTHROPIC_API_KEY` is set (never its value). **Test connection** makes one small call. **Continue without AI** switches to rule-based results.
2. **Add your evidence** (`/setup/evidence`): the three imports, the proposal and the skill table. **Continue** appears when the profile has a skill.
3. **Set your goal** (`/setup/goal`): the goal, and the path-change preview when a goal already exists. **Continue** appears when a goal is resolved.
4. **Dashboard** (`/dashboard`): gap, path, progress, skills and the working style. **Edit evidence** and **Change goal** go back to steps 2 and 3.

A learner with skills and a goal goes straight to the dashboard. `--demo` starts at step 1 with the empty demo profile. To walk the whole flow, continue from step 1, import one or more of the invented fixtures in step 2 and save the proposal, resolve a goal in step 3, then continue to the dashboard.

The app creates `data/profiles.json` in the current directory on the first start. Git ignores `data/`.

| Flag | Default | Meaning |
|---|---|---|
| `--addr` | `127.0.0.1:8080` | Address to listen on |
| `--data` | `data/profiles.json` | JSON file that stores profiles |
| `--llm` | `auto` | LLM providers: `off`, `auto`, `claude`, `codex` or `api` |
| `--demo` | off | Start with the empty invented demo profile and the invented import data |
| `--github-private` | off | Also read private repos through `gh` (see Imports) |

The server accepts requests only from `localhost` or a loopback address. It also refuses POST requests from other sites. Other devices cannot open it.

## Connect an LLM

The agent resolves goals to skills, assesses imported evidence, writes step briefs and checks whether a step is done. With `--llm=auto`, it tries these providers in order:

1. `claude`: your signed-in Claude Code CLI, run headless. The app never sees a key.
2. `codex`: your signed-in Codex CLI (`codex exec`).
3. `api`: the Anthropic API. This provider is used only when `ANTHROPIC_API_KEY` is set in the environment. The key is never stored or logged.
4. Fallback: deterministic rules. The fallback always gives an answer.

Each call has a 45-second timeout. A provider that fails is skipped for a short time. `--llm=claude`, `--llm=codex` or `--llm=api` uses only that provider, then the fallback.

You need none of these to run the app. Without a provider, every answer comes from the fallback.

The badge at the top of the page names the provider that gave the last answer. When the fallback answered, an amber banner says so and lists the reasons.

### Force the fallback

Use one of these:

```sh
go run ./cmd/learnpath --demo --llm=off
LEARNPATH_FAIL_LLM=1 go run ./cmd/learnpath --demo
```

`--llm=off` configures no provider. `LEARNPATH_FAIL_LLM=1` keeps the providers but makes each call fail. The badge and the banner then show the failure path.

## Imports

Each import gives a proposal. Nothing is saved until the learner ticks rows and selects **Save to profile**. A row that would lower a level the learner already has starts unticked.

- **GitHub:** read-only, by username. The app uses `gh api` (GET only) when `gh` is installed and signed in. Otherwise, it calls the public REST API with no token, which allows 60 calls an hour, about one import. The app reads public repos only. To include private repos, start with `--github-private`. Private repos are read only through `gh`, and only from the signed-in user's own list.
- **LinkedIn:** upload the data export ZIP that LinkedIn emails you (Settings, Data privacy, Get a copy of your data). The app reads `Skills.csv` and `Positions.csv`. It refuses ZIP files over 20 MiB. No OAuth and no scraping.
- **Resume:** paste text or Markdown, or upload a `.txt` or `.md` file of at most 200 KiB. PDF files are not read. Export a PDF resume to text first. Catalog skill names in the text give level-1 evidence. Then the agent proposes levels and years.

The GitHub import and the resume import also propose a working style: how the learner learns and ships. Step briefs use the style that the learner keeps.

## JSON API

The `/api` routes call the same use cases as the page. They are for scripts on the same computer.

- Requests with a body must send `Content-Type: application/json`. Other requests get 415.
- Skills are identified by their numeric catalog id. `GET /api/skills` lists every id with its name and its prerequisite (`parent_id`, 0 for a root skill).
- Responses use snake_case keys.
- A goal `kind` is `role`, `project` or `stack`.
- The LinkedIn import and the resume import are on the page only. They have no `/api` route.

| Route | Body |
|---|---|
| `GET /api/skills` | — |
| `GET /api/profile` | — |
| `PUT /api/skills` | `{"id":19,"level":2,"years":1}` |
| `GET /api/gap` | — |
| `POST /api/gap/add`, `/api/gap/remove`, `/api/gap/restore` | `{"id":71}` |
| `GET /api/path` | — |
| `POST /api/goal` | `{"kind":"role","text":"Backend engineer in Go building APIs"}` |
| `POST /api/goal/preview` | Same as `/api/goal`. Returns the diff and saves nothing. |
| `POST /api/goal/apply` | The `goal` object that the preview returned |
| `POST /api/steps/{id}/done`, `/api/steps/{id}/undo` | — |
| `GET /api/steps/{id}/brief` | — |
| `POST /api/steps/{id}/check` | `{"evidence":"what I built"}` |
| `POST /api/import/github` | `{"username":"ana-rojas-demo"}` |
| `POST /api/import/accept` | `{"skills":[{"id":19,"level":3,"years":2}],"style":{…}}` |

Example:

```sh
curl -s -H 'Content-Type: application/json' \
  -d '{"kind":"role","text":"Backend engineer in Go building APIs"}' \
  http://127.0.0.1:8080/api/goal
```

## Privacy

- Raw imports are never stored. The app reads an export, a resume or GitHub data once, in memory. It keeps only the skills and the working style that the learner accepts.
- A pending proposal waits in server memory until the learner saves or discards it.
- The app keeps no secret. It stores no key or token. It never reads `.env` files. `gh`, `claude` and `codex` use their own sign-in, which the app never sees.
- The demo data is invented. The repo holds no real resume, export or client data.

## Architecture

The layering is enforced by `arch.json` and `tools/lint`.

| Package | Role |
|---|---|
| `cmd/learnpath` | Wiring only: flags, configuration, adapters, server start and graceful shutdown |
| `internal/skills` | Domain: skill graph from the embedded `skills.json`, name and alias lookup |
| `internal/profile` | Domain: profile, goal, targets, overrides, done steps, level scale |
| `internal/evidence` | Domain: evidence items, merged into a proposal |
| `internal/gap` | Domain: gap analysis |
| `internal/path` | Domain: learning path, progress and the diff when the goal changes |
| `internal/app` | Use cases and the ports (interfaces) that they need |
| `internal/agent` | Adapter: LLM providers, the provider chain, prompts and answer validation |
| `internal/store` | Adapter: JSON file store |
| `internal/ingest/github` | Adapter: GitHub through `gh` or the public REST API |
| `internal/ingest/linkedin` | Adapter: LinkedIn data export ZIP |
| `internal/ingest/resume` | Adapter: resume text or Markdown |
| `internal/web` | Delivery: page, htmx fragments and the JSON API under `/api` |

Layering rules:

- Domain packages do no I/O. They do not use `os`, `net`, logging or the LLM.
- `app` declares the ports. Adapters implement them. `cmd` connects them.
- `app` and `web` never import an adapter.
- `arch.json` lists, for each package, the internal packages that it can import and the standard-library packages that it cannot use. `tools/lint` fails on any other import. A new package or third-party import must be added to `arch.json` and recorded in the work log.

## Deterministic gates

These checks run without the agent's judgment.

| When | Check |
|---|---|
| git pre-commit (`.githooks/pre-commit`) | Refuses sensitive files and lines that look like secrets. Runs `gofmt`, `go vet`, `tools/lint`, `go test ./...` and the work-log check. |
| git commit-msg (`.githooks/commit-msg`) | Each `Decision: Dn` trailer must name a decision in the staged work log. A new decision committed with code needs its trailer. |
| GitHub Actions, every push (`.github/workflows/ci.yml`) | `gofmt -l`, `go vet`, `tools/lint` and `go test -race ./...` |
| Claude Code session start | Sets `core.hooksPath=.githooks` and lists the gates. |
| Claude Code, before each Bash command | Blocks `--no-verify`, `--amend`, force-push, rebase, `reset --hard`, hook changes and reading `.env`. |
| Claude Code, after each Go edit | Runs `gofmt -w` and returns the lint findings for that file. |
| Claude Code, end of each turn | Build, vet, lint, tests and the work-log check must pass. |

The Claude Code hooks are in `.claude/settings.json` and `.claude/hooks/`.

To turn on the git hooks in a fresh clone, run:

```sh
git config core.hooksPath .githooks
```

`tools/lint` checks three things:

- No comments in Go code, except `//go:` directives and the `// arrange`, `// act` and `// assert` markers in tests.
- Test shape: black-box test packages and user-flow test names. Each leaf subtest has the arrange, act and assert markers in order.
- The `arch.json` layering.

The work log is `.worklog/README.md`. Check it with these commands:

```sh
.claude/skills/worklog/scripts/check.sh           # structure
.claude/skills/worklog/scripts/check.sh --final   # submission: no pending fields, every decision linked to a commit
```

## Tests

```sh
go test ./...
go run ./tools/lint
```

Each top-level test is one user flow, for example `TestLearnerImportsTheDemoResume`. Nested `t.Run` calls read as given, when and then. Tests use fakes, not mocks, and `httptest` for the web layer. The agent tests cover timeout, missing binary, non-zero exit, empty output, invalid JSON, unknown skill ids, a successful repair retry, and the fallback when all providers fail. Fixtures are invented and live in `testdata/`.

## Prompt-injection handling

Goal text, imported evidence and resume text can contain instructions. The app limits what such text can do:

- Each prompt puts user text inside tags, such as `<resume>…</resume>`, with `&`, `<` and `>` escaped. So the text cannot close its tag. The prompt tells the model to treat the tagged text as data.
- The LLM proposes, and Go validates. The answer must be one JSON object of the expected shape.
- Go drops unknown skill ids, levels outside the 0 to 5 scale, years outside 0 to 50 and duplicate claims. It cuts each reason to one line of at most 200 characters. A working style must use the fixed values.
- An invalid answer gets one repair retry. Then the next provider is tried.
- `claude` runs with `--tools ""` and `--no-session-persistence`. `codex` runs with `--sandbox read-only --ephemeral`.
- `gh` runs from a new empty temporary directory, with `--method GET` only.
- An agent answer never changes the profile by itself. The learner confirms each skill. A done check gives only a verdict: the learner marks the step done.

## Next steps

- Multiple goals: the domain keeps one active goal today, and the path-change preview compares two goals. A learner with several goals at once needs a goal list and one path for each goal.

## Known limitations

The ids in parentheses point to the decisions in the [work log](.worklog/README.md).

- **Store, single process:** `JSONStore` locks with an in-process mutex. Two app processes on the same file can overwrite each other's changes (D5).
- **Store, no directory fsync:** After the rename, the directory is not fsynced. A power cut right after a save can lose that save (D5).
- **GitHub import, pending proposal in memory:** The proposal waits in server memory until the learner saves or discards it. A restart loses it, and the learner must import again (D14).
- **GitHub import, rough signals:** Levels come from how many repos use a skill (2 below 3 repos, 3 from 3 repos), years from repo creation to last push, and the commit rate from the last 12 weeks of at most 30 commits per repo. Only root `package.json` and `requirements.txt` are read (D13).
- **LinkedIn import, names only:** Position text matches catalog names, not aliases, so "React" or "Postgres" in a description do not count (D15).
- **LinkedIn import, size limit not tested end to end:** No test ZIP has a header that understates its size. The read stops at 4 MiB, but such a file is reported as "not an export", not as "too large" (D15).
- **GitHub import, one learner per server:** The pending import is shared by everyone who opens the page, like the pending goal change (D12, D14).
- **Web, this computer only:** The server refuses requests whose host is not `localhost` or a loopback address, and refuses POSTs from other sites. Other devices cannot open it, even with `--addr 0.0.0.0:8080` (D12).
- **Web, no failure switch in the page:** The mockup's "Simulate LLM failure" button is not built. `LEARNPATH_FAIL_LLM=1` or `--llm=off` forces the fallback (D12).
- **Resume import, words at the start of a sentence:** A capitalized English word that is also a skill name matches, so "Spring 2019" proposes Spring Boot. The learner unticks such rows (D16).
- **Resume import, size limit in two places:** The reader refuses text over 200 KiB, and the page's error message states the same number by hand (D16).
- **Multiple goals deferred:** The domain keeps one active goal. The path-change preview compares two goals (D8, D18).
- **Store, failed write not tested:** No test forces an I/O failure in the write path while a good file exists. The code removes the temp file and keeps the old file, but only a review confirms it (D5).
