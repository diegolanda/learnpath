#!/usr/bin/env bash
cd "$CLAUDE_PROJECT_DIR" 2>/dev/null || exit 0
if git rev-parse --git-dir >/dev/null 2>&1; then
  git config core.hooksPath .githooks
  chmod +x .githooks/* .claude/hooks/*.sh .claude/skills/worklog/scripts/*.sh 2>/dev/null
fi
cat <<'MSG'
Deterministic gates are active for this repo:
- git pre-commit: secrets, sensitive files, gofmt, go vet, tools/lint (no comments, test shape, arch.json), go test, work log structure
- git commit-msg: every "Decision: Dn" trailer must exist in the staged work log; a new Dn committed with code needs its trailer
- after each Go edit: gofmt + lint findings for that file are reported back to you
- before you finish a turn: build, vet, lint and tests must pass
Use the worklog skill whenever a real decision is made or a commit is prepared.
MSG
