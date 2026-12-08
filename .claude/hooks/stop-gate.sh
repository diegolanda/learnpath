#!/usr/bin/env bash
input=$(cat)
echo "$input" | grep -qE '"stop_hook_active"[[:space:]]*:[[:space:]]*true' && exit 0
cd "$CLAUDE_PROJECT_DIR" || exit 0
[ -f go.mod ] || exit 0
report() { echo "Quality gate failed ($1). Fix before finishing:" >&2; echo "$2" | tail -40 >&2; exit 2; }
out=$(gofmt -l . 2>&1); [ -n "$out" ] && report "gofmt" "$out"
out=$(go build ./... 2>&1) || report "build" "$out"
out=$(go vet ./... 2>&1) || report "vet" "$out"
if [ -d tools/lint ]; then out=$(go run ./tools/lint 2>&1) || report "lint" "$out"; fi
out=$(go test ./... 2>&1) || report "tests" "$out"
if [ -f .worklog/README.md ]; then out=$(.claude/skills/worklog/scripts/check.sh 2>&1) || report "work log" "$out"; fi
exit 0
