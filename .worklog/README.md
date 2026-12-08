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
| Stack you built in              |     |
| Interface (API, CLI, UI, other) |     |
| Coding agent(s) and model(s)    |     |
| LLM used in the agent feature   |     |
| Extensions built, if any        |     |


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

## Anything else

Known limitations:

- **Store, single process:** `JSONStore` locks with an in-process mutex. Two app processes on the same file can overwrite each other's changes (D5).
- **Store, no directory fsync:** After the rename, the directory is not fsynced. A power cut right after a save can lose that save (D5).
- **Store, failed write not tested:** No test forces an I/O failure in the write path while a good file exists. The code removes the temp file and keeps the old file, but only a review confirms it (D5).
