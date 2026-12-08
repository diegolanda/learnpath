---
name: worklog
description: Record hackathon decisions in .worklog/README.md and tie them to commits. Use whenever a real choice between alternatives is made (architecture, data, testing, tooling, interface, agent setup, a new dependency), before preparing any commit, and when asked to update, link or verify the work log.
---

# Work log

Judges read `.worklog/README.md` next to the git history. Every decision must be traceable:
logged **in the same commit as the first code that carries it out (or earlier)**, and every commit
that carries it out ends with a `Decision: Dn` trailer. The git hooks enforce this; this skill is
how you satisfy them without fighting them.

## Is it a decision?

Log it when there were at least two viable options and the choice shapes the code: package
boundaries, data model, persistence, provider strategy, a dependency, test approach, UI approach,
failure handling, a hook or gate. Do not log routine steps (renames, fixing a test, formatting).

## Workflow

1. **Create the entry** — never hand-number:
   ```bash
   .claude/skills/worklog/scripts/new.sh "Short decision title" <day-number>
   ```
   It prints the new id (e.g. `D4`) and inserts a blank block in the right place.
2. **Fill the block** (Area, Context, Options considered, Choice, Why). Rules:
   - Options: at least two real alternatives, separated by `;`.
   - Why: include the trade-off accepted.
   - Keep each field to one or two lines. No names, paths, emails.
   - **Agent's role:** state what you (the agent) proposed or did, then leave `TODO(me):` for the
     user to write where they steered, corrected or overruled. Never invent the user's part.
   - Leave `Commits: pending` and `Looking back: —`.
3. **Show the entry to the user** and wait for agreement on the choice before writing the code.
4. **Commit** the entry with the first code that implements it:
   ```
   Short imperative summary

   Decision: D4
   ```
   One trailer line per decision carried out. Later commits that continue the same decision get
   the same trailer. Routine commits get none.
5. **Link hashes** at natural breakpoints (end of a stage), as its own commit:
   ```bash
   .claude/skills/worklog/scripts/link-commits.sh
   git commit -am "Link work log entries to commits"
   ```
   Never amend to add hashes: amending and rebasing are blocked and would break traceability.

## Checks

```bash
.claude/skills/worklog/scripts/check.sh          # structure: sequential ids, all fields, no empty core fields
.claude/skills/worklog/scripts/check.sh --final  # submission: no pending/TODO(me), every Dn has a tagged commit,
                                                 # template + example removed, build table filled, ≤200 lines
.claude/skills/worklog/scripts/next-id.sh        # peek at the next id
```

What the hooks enforce, so you know why a commit was refused:

| Gate | Fails when |
|---|---|
| pre-commit → `check.sh` | ids not sequential, a field missing, Context/Options/Choice/Why empty |
| commit-msg | trailer malformed (`Decision: D7` exactly), trailer names an id not in the staged log, a new Dn is committed together with code but without its trailer |
| Stop hook | `check.sh` fails at the end of your turn |

If a commit is refused, fix the cause. Never use `--no-verify`, `--amend` or edit the hooks.

## Before submission

Fill every "Looking back" with the user, run `link-commits.sh`, then `check.sh --final` must pass.
