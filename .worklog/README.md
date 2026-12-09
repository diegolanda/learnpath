# Work log

Record the decisions that shaped your solution, and why you made them. Pick real choices you had to weigh, not every small step. Judges and reviewers read this alongside your code, demo and agent files.

Keep it short: a few lines per field is enough. Don't put your name or other personal details in this file.

## Linking decisions to your git history

Every decision must be traceable in your commits. Follow these three rules:

1. **Give each decision an ID**: `D1`, `D2`, `D3`, and so on, in the order you make them.
2. **Log it when you make it.** Add the entry to this file in the same commit as the first code that carries the decision out, or in an earlier commit. Don't write the log at the end.
3. **Tag every commit that carries the decision out** with a trailer on the last line of the commit message:
   ```
    Add retry wrapper for outbound HTTP calls
   
    Decision: D4
   ```

    A commit that carries out more than one decision gets one trailer line per decision.

Don't squash, rebase or force-push your history, because that removes the link between this log and your code.

Check your links before you submit:

```
git log --grep="Decision: D4" --oneline
git log --oneline -- .worklog/README.md
```

The first command should list the commits for that decision. The second should show this file growing over the five days, not appearing in one commit at the end.

## About your build


|                                 |     |
| ------------------------------- | --- |
| Stack you built in              | Go 1.27 (home stack TypeScript, medium tier) |
| Interface (API, CLI, UI, other) |     |
| Coding agent(s) and model(s)    |     |
| LLM used in the agent feature   |     |
| Extensions built, if any        | GitHub Actions CI on every push (D17) |


## Decisions



### D1. Deterministic quality gates (git hooks + Claude Code hooks + custom lint)

- **When:** day 1
- **Area:** tooling, quality gates
- **Context:** A coding agent writes most of the code in five days. Rules in CLAUDE.md alone can be ignored or forgotten.
- **Options considered:** rules in CLAUDE.md only; CI checks after push; local gates in git hooks, Claude Code hooks and a custom Go lint
- **Choice:** git pre-commit and commit-msg hooks, Claude Code hooks (Bash guard, post-edit gofmt and lint, Stop gate) and `tools/lint`.
- **Why:** Every gate runs locally and gives the same result each time, and the agent gets feedback before it ends a turn. Trade-off: slower commits and turns, and hook bugs block work.
- **Agent's role:** The kit was drafted in a separate Claude chat and reviewed by me. TODO(me): -
- **Commits:** `513bf8d`
- **Looking back:** —

### D2. No comments in Go code, enforced by lint

- **When:** day 1
- **Area:** code style
- **Context:** Agent-written comments often repeat the code or go out of date. Judges read the code.
- **Options considered:** normal Go comments; godoc on exported names only (lint `-comments godoc`); no comments, only `//go:` directives and AAA test markers
- **Choice:** no comments in Go code. `tools/lint` fails on any other comment and runs in the hooks.
- **Why:** Intent must live in names, types and small functions. Trade-off: no godoc for exported names, and some code needs extra renames or extracted functions.
- **Agent's role:** The kit was drafted in a separate Claude chat and reviewed by me. TODO(me): -
- **Commits:** `513bf8d`
- **Looking back:** —

### D3. Layered architecture enforced by arch.json

- **When:** day 1
- **Area:** architecture
- **Context:** The app has pure domain logic plus adapters for LLM CLIs, files, GitHub and uploads. An agent can easily add an import across layers.
- **Options considered:** flat package layout by convention; layers described in CLAUDE.md only; layers declared in `arch.json` and checked by `tools/lint`
- **Choice:** `arch.json` gives each package a role, its allowed imports and its denied stdlib packages. `tools/lint` fails on an undeclared package or a forbidden import.
- **Why:** Domain stays free of I/O, and `app` owns the ports, so tests use fakes. A new package or third-party import becomes an explicit decision. Trade-off: each new package needs an `arch.json` edit.
- **Agent's role:** The kit was drafted in a separate Claude chat and reviewed by me. TODO(me): -
- **Commits:** `513bf8d`
- **Looking back:** —

### D4. Parent links in skills.json are prerequisites

- **When:** day 1
- **Area:** data model, domain
- **Context:** `skills.json` is a tree of 100 skills with `parent_id`, at most two levels below a root. The path needs an order, and the gap needs to know what a target depends on.
- **Options considered:** pure taxonomy (parent is only a category); parent = prerequisite; LLM-inferred prerequisites per goal
- **Choice:** A parent is a prerequisite of its children. `skills.Graph` gives `Ancestors` root first, and the path puts ancestors before the target.
- **Why:** The order is deterministic, testable and needs no LLM call. Trade-off: some links are categories, not real prerequisites (for example, Jira under Project Management), and a skill cannot have two prerequisites.
- **Agent's role:** I listed the three options and proposed parent = prerequisite, with validation for unique ids, known parents and no cycles. TODO(me): -
- **Commits:** `a79dd92`
- **Looking back:** —

### D5. Persist profiles as a JSON file

- **When:** day 1
- **Area:** persistence
- **Context:** The app keeps only accepted profiles, for one local user, in a demo. Raw imports are never stored.
- **Options considered:** JSON file; SQLite via `modernc.org/sqlite`; memory only
- **Choice:** `store.JSONStore` writes one JSON file. It implements the `Store` port in `internal/app`. `Update` runs read, change and write under one mutex, and each write goes to a temp file that is then renamed over the old file. A damaged file is never overwritten.
- **Why:** No new dependency, the file is easy to inspect in the demo, and the rename prevents a half-written file. Trade-off: no queries, no safety across processes, no directory fsync after the rename, each save rewrites the whole file, and one damaged profile blocks the whole file until it is fixed.
- **Agent's role:** I listed the three options and proposed the JSON file with an atomic rename. TODO(me): Proceed with suggestion
- **Commits:** `310457e`
- **Looking back:** —

### D6. Conflicting evidence is flagged for the learner to resolve

- **When:** day 1
- **Area:** data model, UX
- **Context:** LinkedIn, resume, GitHub and the agent can disagree on one skill, for example level 1 against level 4, or 1 year against 6 years.
- **Options considered:** take the strongest item silently; take the strongest level and the most years; propose a value but flag the conflict and ask the learner
- **Choice:** `Merge` still proposes the strongest level and the most years, and adds a `Conflict` with every claim when levels differ by 2 or more, or when known years differ by more than 2 or by at least 2x and 1 year. Zero years means unknown and is ignored. The UI asks the learner to resolve each conflict.
- **Why:** The learner knows the truth, and a silent choice can put a wrong level into the path. Trade-off: more questions for the learner, and the thresholds are a guess to tune.
- **Agent's role:** I proposed the strongest level and the most years. TODO(me): Learner will confirm on conflicting information.
- **Commits:** `660600e`
- **Looking back:** —

### D7. Learning path order and hours estimate

- **When:** day 1
- **Area:** domain, path
- **Context:** The gap gives a set of skills with a current and a required level. The learner needs one order to follow and a time estimate that can change when the goal changes.
- **Options considered:** shortest-first topological sort; depth-only sort; goal-priority depth-first walk
- **Choice:** Goal-priority depth-first walk. For each goal target in goal order, the path lists its unmet ancestors root first, then the target, and skips skills already listed. Added skills follow, in the order the learner added them. Other ties go to the lowest skill id. A step costs (required level − current level) × hours per level: 20 for a root skill, 12 at depth 1, 8 at depth 2.
- **Why:** The learner works on the first goal target first, and the same gap always gives the same path, with no LLM call. Trade-off: cost is linear per level, the hours are a fixed guess per depth and not per skill, and the order cannot see links that `skills.json` does not have.
- **Agent's role:** I proposed a shortest-first topological sort and the per-depth hours. I overruled the shortest-first tie-break it proposed: it pushed the goal's core skill (Golang, 60 h) to the end of the path. I chose goal-priority order so the agent's ranking of targets shows in the path, and accepted linear hours per level as a simplification.
- **Commits:** `fd227ec`
- **Looking back:** —

### D8. Record the level reached on done steps, keep the profile unchanged

- **When:** day 1
- **Area:** data model, progress
- **Context:** A done step can carry over to a new goal that needs a higher level of the same skill. With done as a plain list of skill ids, the diff calls that step carried and the hours left come out too low.
- **Options considered:** raise the profile level when a step is done; store the level reached in Done
- **Choice:** `Profile.Done` becomes a map from skill id to the level reached. A step is done when the level reached is at least its required level. Below that, the step stays on the path from the level reached, with only the hours for the levels still to gain, and the diff lists it as partly carried. Marking a step done again stores the latest level, so the learner can correct a mistake. `internal/path` may now import `internal/profile` to name the level type.
- **Why:** The profile keeps what the evidence and the learner confirmed, and progress on the path stays separate from it. Trade-off: a level reached on the path never feeds back into the gap, and one more domain package depends on `profile`. The store file moves to version 2, so files from version 1 are refused, not converted.
- **Agent's role:** I found that carried done steps hid extra hours and asked which way to go. The agent flagged that done steps could carry over to a goal needing a higher level and under-count hours. I chose to store the level reached instead of raising the profile, so progress keeps its history and partial credit shows in the path-change diff.
- **Commits:** `fa69be3`
- **Looking back:** —

### D9. Use the learner's signed-in CLI as the LLM provider

- **When:** day 1
- **Area:** agent, LLM provider, secrets
- **Context:** The agent feature needs an LLM. The project rule says that the app never keeps a secret, and the demo runs on the learner's own machine.
- **Options considered:** API key in config; the learner's signed-in `claude` or `codex` CLI, run headless; a local model through Ollama
- **Choice:** `ClaudeCLI` runs `claude -p --output-format json --tools "" --no-session-persistence` with the prompt on stdin, from a temp directory. `CodexCLI` runs `codex exec --ephemeral --sandbox read-only -o <file> -` the same way. `AnthropicAPI` runs only when `ANTHROPIC_API_KEY` is already in the environment. The JSON shape goes in the prompt, not in `--json-schema`, so all providers keep the one `Complete(ctx, prompt)` interface.
- **Why:** The learner's subscription pays, and the app never sees or stores a key. The CLIs run without `ANTHROPIC_API_KEY` in their environment, so they cannot bill the key. `claude` gets no tools. `codex` has no such flag, so it runs in a read-only sandbox where it can still read files. Trade-off: each call starts a process (about 8 s), output depends on the CLI version, and the CLI must be installed and signed in.
- **Agent's role:** I ran `claude --help` and `codex exec --help`, chose the flags for headless JSON output with no tools, and checked one real call (about 8 s, all ids valid). I chose the signed-in CLI over Ollama and stored API keys: it reuses my existing subscription, keeps 'never keep a secret' true by design, and judges with Claude Code can run it as is.
- **Commits:** `a7301d4`
- **Looking back:** —

### D10. Provider chain that ends in a deterministic fallback

- **When:** day 1
- **Area:** agent, failure handling
- **Context:** Any LLM call can time out, fail to start, exit non-zero or return nothing. The demo must work offline and when `LEARNPATH_FAIL_LLM=1` forces failure.
- **Options considered:** one provider and show an error; retry the same provider; an ordered chain of providers that ends in deterministic rules
- **Choice:** The agent tries `ClaudeCLI`, `CodexCLI`, `AnthropicAPI`, then the task's deterministic fallback. One answer has a 50 s budget in total. Each provider gets 45 s or the time left in the budget, whichever is less, and that time also covers its repair retry. A provider that fails (timeout, missing binary, exit code, empty output) is skipped for 5 minutes. A provider is not skipped when it only gave invalid JSON, because it is reachable, or when it timed out only because the budget left it less than 45 s. The CLIs run in a new empty temp directory, which is removed after the call. `LEARNPATH_FAIL_LLM=1` makes every provider fail. `--llm=off|auto|claude|codex|api` selects the chain. Each result carries `Source`, `Degraded` and `Warnings`, and the UI will show a source badge and a banner when degraded.
- **Why:** The learner always gets an answer, and the badge says how good it is. Trade-off: the learner waits at most about 51 s (the budget plus 1 s for a stopped CLI to exit). A slow first provider can use up the budget before a faster one is tried, and a provider that failed once is not tried again for 5 minutes, even if it has recovered. Fallback answers are generic (name matching, fixed templates).
- **Agent's role:** I proposed one chain shared by the four agent tasks. Each task has its own deterministic fallback, which runs when every provider fails. I asked for the fallback to be visible, not silent. The source badge and degraded banner are the demo's failure-handling moment.
- **Commits:** `49e4bbb`, `a7301d4`, `7d4812a`
- **Looking back:** —

### D11. The LLM proposes, Go validates

- **When:** day 1
- **Area:** agent, validation
- **Context:** LLM output can be invalid JSON, use skill ids that are not in the catalog, or give levels outside 0–5.
- **Options considered:** trust the output; reject the whole answer on any problem; parse into a Go struct, drop invalid parts with a warning, retry once with a repair prompt
- **Choice:** Each task decodes into a strict Go struct (unknown fields refused). Unknown skill ids, out-of-range levels and duplicates are dropped with a warning, and text and lists are cut to fixed limits. Learner text is quoted in tags, with `<` and `>` escaped. On a decode error or an answer with nothing usable left, the same provider gets one repair prompt with the problem. If that fails too, the chain moves to the next provider.
- **Why:** The catalog and the level scale stay the only source of truth, and one bad item does not lose the rest of the answer. Trade-off: a repair retry doubles the cost of a bad answer, and dropped items can leave a goal with fewer targets. Goal and brief answers are cached in memory, but done checks are not, because the learner's work can change between two checks.
- **Agent's role:** I proposed drop-with-warning per item and one repair retry per provider. TODO(me)
- **Commits:** `a7301d4`
- **Looking back:** —

### D12. Server-rendered html/template + htmx instead of a SPA

- **When:** day 1
- **Area:** web, UI approach
- **Context:** One page with three sections needs partial updates: gap chips, path steps, step brief, goal-change diff, degraded banner and source badge. `web` talks only to `app`.
- **Options considered:** React SPA over a JSON API; `html/template` + htmx, with a JSON API under `/api` for the same actions; JSON API + CLI only
- **Choice:** `net/http` + `html/template` render the page and its fragments. htmx swaps fragments. htmx is one vendored JS file, embedded and served by the binary. `/api` JSON routes call the same `app` use cases.
- **Why:** The UI stays in Go with the stdlib, with no Node toolchain or build step. Each partial update is one handler and one template block, and `httptest` checks the HTML directly. Trade-off: client interactions are limited to htmx swaps, and the page needs JS for partial updates.
- **Agent's role:** I proposed the three options and recommended htmx + templates with a parallel `/api`. TODO(me)
- **Commits:** `3e0b05c`, `0233eca`
- **Looking back:** —

### D13. GitHub read-only through the gh CLI, public REST as fallback

- **When:** day 1
- **Area:** ingest, GitHub, secrets
- **Context:** GitHub evidence needs repo languages, manifests, test files and commit messages. The app must never keep a token, and GitHub limits unauthenticated calls to 60 an hour.
- **Options considered:** OAuth app; personal access token in config; the learner's signed-in `gh` CLI, with the unauthenticated public REST API when `gh` is missing or signed out
- **Choice:** `internal/ingest/github` reads through a small `Client` interface with one method, a GET of an API path. `GHClient` runs `gh api <path>` from a new empty temp directory. `RESTClient` calls `https://api.github.com` with no token. `GHClient` always passes `--method GET`. Without `gh` or its login (checked once at startup), the importer uses `RESTClient`. The importer reads only public repos, through `gh` too, unless the learner starts the server with `--github-private`. It reads the 10 most recently pushed non-fork repos, and private repos only from the signed-in user's own list. For each repo it reads the languages, the file tree (manifests, `Dockerfile`, `.github/workflows`, `*.tf`, test files), the learner's own last 30 commit messages, and the contents of `package.json` and `requirements.txt` when they exist. Skills come from fixed tables (language → skill, manifest → skill, npm package → skill such as `react` → React.js). With `--demo`, a canned GitHub answer for the demo learner replaces the network. `internal/ingest/github` may import `internal/profile`, so that evidence levels use the named scale.
- **Why:** The `gh` login gives 5000 calls an hour, and the app never sees the token. Without `gh`, the import still works for public repos. Trade-off: one import costs 3 to 5 calls per repo (up to 51 in total), so the public API allows about one import an hour. Private repos are left out by default, because they can hold client code that would then show in the UI or the demo. A learner whose work is only in private repos must opt in with `--github-private`, and private repos show only through `gh`. The demo answer is fixed, so the demo does not show live GitHub calls. The mapping tables see only the skills that they list.
- **Agent's role:** I listed the three options, checked that `gh api` takes `--method GET`, and proposed the call budget and the mapping tables. TODO(me)
- **Commits:** `18647db`, `91cd2a2`, `377625a`
- **Looking back:** —

### D14. Store the working style on the profile, hold import proposals in memory

- **When:** day 1
- **Area:** data model, profile, ingest
- **Context:** `app.StepBrief` sends an empty `WorkingStyle` because the profile does not store one. Imports give a proposal that the learner must confirm, and raw imports must never be stored.
- **Options considered:** keep `WorkingStyle` in `app` and store it in a second store record; move `WorkingStyle` into `profile` and store it on `Profile`; recompute the style from GitHub on each brief
- **Choice:** `WorkingStyle` and `LearningMode` move from `app` to `profile`, and `Profile` gets a `Style` field. `app.ImportGitHub(username)` returns an `Import`: the merged `evidence.Proposal`, the proposed style and the agent `Outcome`. Nothing is saved. `app.AcceptImport` checks each skill id against the catalog and saves only the skills and the style that the learner accepted. The web layer holds the pending import in memory, as it does for a pending goal change. A row that would lower a level the learner already has starts unticked. A save from the page must carry the token of the open import and may only accept its rows. `POST /api/import/accept` holds no state: it saves catalog skills and a style, like `PUT /api/skills`. The store file stays at version 2, because an old file without `style` loads as an empty style.
- **Why:** The style is part of what the learner confirmed, so it belongs with the profile, and `StepBrief` can read it with no extra port. Trade-off: one more domain type, and a pending import is lost when the server restarts.
- **Agent's role:** I found the empty style in `StepBrief` (listed as a known limitation) and proposed moving the type to the domain. TODO(me)
- **Commits:** `2941ea3`, `91cd2a2`, `377625a`
- **Looking back:** —

### D15. LinkedIn through the member's data export, not the API

- **When:** day 1
- **Area:** ingest, LinkedIn, privacy
- **Context:** LinkedIn holds the learner's listed skills and job history. Its open API gives only name, headline, photo and email unless LinkedIn approves the app as a partner.
- **Options considered:** OAuth API; scraping the profile page; the member's own data export ZIP, uploaded by the learner
- **Choice:** `internal/ingest/linkedin` reads the uploaded ZIP from an `io.ReaderAt` and keeps nothing. It refuses ZIPs over 20 MiB, with more than 500 entries, or with a CSV that unpacks to more than 4 MiB. It reads `Skills.csv` (Name) and `Positions.csv` (Title, Description, Started On, Finished On). Names map with `skills.FindByName`. A listed skill, or a skill that positions only mention, is level 1. A listed skill that positions also mention gets level 2, or level 3 from 3 years. Years are the months of the positions that mention the skill, with overlaps counted once and end dates capped at today. A ZIP that holds a CSV twice, or a CSV without its required column, is refused. The import reuses the GitHub proposal, its token and its card, with a LinkedIn source chip. It does not call the agent and proposes no working style. `--demo` offers an invented export built in code.
- **Why:** The export holds the member's real data with no partner approval, no scraping and no login to keep. Trade-off: the learner must request the export and wait for LinkedIn's email. Mentions are matched by catalog name only, so "Go" in a description does not count for Golang, and short generic names are skipped.
- **Agent's role:** I chose the size limits, the level rule and the name matching, and I kept the agent out of this import so that it stays fast and deterministic. TODO(me)
- **Commits:** `77769a1`, `91cd2a2`, `377625a`
- **Looking back:** —

### D16. Resume as pasted text or Markdown, no PDF parsing

- **When:** day 1
- **Area:** ingest, resume, dependencies
- **Context:** A resume names skills, years and context in prose. Most resumes are PDF files, and the stdlib cannot read PDF text.
- **Options considered:** `github.com/ledongthuc/pdf`; shell out to `pdftotext`; text or Markdown, uploaded or pasted
- **Choice:** `internal/ingest/resume` reads text of at most 200 KiB that is valid UTF-8. Catalog names and aliases in the text give level-1 evidence. The goal fallback's word matcher, with its plural and lowercase guards, moves from `agent` to `skills.Graph.Mentions` so that both use one rule. The matcher also splits words on Markdown marks, and it skips lowercase "design" and "mobile". Then `Agent.Assess` reads the text, quoted in tags with `&`, `<` and `>` escaped, for levels, years and a working style. The import reuses the proposal, its token and its card, with a "Resume" source chip. When the agent is degraded, the proposal holds the name matches only, with no style, and the page shows the amber banner. The text is never stored. `--demo` offers an invented resume. The PDF library leaves `arch.json`.
- **Why:** No new dependency and no external binary, so the import works on every machine. A learner can export any resume to text. Trade-off: the learner must convert a PDF first, and Markdown marks are not parsed, only split off words.
- **Agent's role:** I moved the name matcher into `skills` so that the resume and the goal fallback cannot drift apart, and I dropped the rules-only style for a resume, because a resume without the agent says nothing about how the learner works. TODO(me)
- **Commits:** `c1ba75a`, `0e108c0`, `adbbdf1`
- **Looking back:** —

### D17. Run the same gates in GitHub Actions on every push

- **When:** day 1
- **Area:** CI, gates
- **Context:** The git hooks and Claude Code hooks run only on a machine where they are turned on. A fresh clone has no git hooks until the learner points git at `.githooks`, so a push can skip every gate.
- **Options considered:** rely on the local git hooks only; GitHub Actions that run the pre-commit script; GitHub Actions with the gate commands written out in the workflow
- **Choice:** `.github/workflows/ci.yml` runs on every push, on `ubuntu-latest`, with the Go version from `go.mod`. It fails when `gofmt -l .` prints a file. Then it runs `go vet ./...`, `go run ./tools/lint` and `go test -race ./...`.
- **Why:** The server checks every pushed commit the same way, whatever the local setup. The race detector covers the shared state in the web server and the agent breaker, which the local gates do not check. Trade-off: the secrets scan and the work-log check stay local only, and the gate commands are listed in two places, the hook and the workflow.
- **Agent's role:** I listed the options and chose to write the commands out, because the pre-commit script reads the staged files, and CI has no staged files. TODO(me)
- **Commits:** `2b48d3d`
- **Looking back:** —

### D18. Guided setup wizard before the dashboard

- **When:** day 1
- **Area:** web, UI flow
- **Context:** One long page shows the AI status, three imports, the proposal, the skill table, the goal, the gap and the path at once. A new learner does not know where to start, and the demo video has to scroll.
- **Options considered:** one long page; a wizard of setup steps followed by a dashboard
- **Choice:** `GET /` redirects to the first unfinished step: 1 "Connect your AI", 2 "Add your evidence", 3 "Set your goal", then the dashboard. A learner with skills and a goal lands on the dashboard. A stepper shows steps 1 to 4. Each step renders the existing partials and calls the existing handlers and use cases. A response keeps the learner on the step in the htmx `HX-Current-URL` header. Step 1 shows which providers exist (`claude` CLI, `codex` CLI, `ANTHROPIC_API_KEY` set or not, never its value), tests the connection with one small call, and can switch to rule-based mode. `--demo` starts at step 1 with the demo profile loaded.
- **Why:** Each screen asks for one thing, in the order the domain needs it: evidence before a gap, a goal before a path. No handler or use case changes. Trade-off: one more redirect, and whether step 1 is done is held in server memory, so a restart shows step 1 again.
- **Agent's role:** I mapped each step to the existing partials and chose the htmx current-URL header so that the POST handlers stay unchanged. TODO(me)
- **Commits:** `f22d2d8`, `7de95c0`
- **Looking back:** —

## Anything else

Known limitations:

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
