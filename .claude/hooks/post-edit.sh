#!/usr/bin/env bash
input=$(cat)
file=$(echo "$input" | sed -nE 's/.*"file_path"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' | head -1)
case "$file" in *.go) ;; *) exit 0 ;; esac
[ -f "$file" ] || exit 0
gofmt -w "$file"
cd "$CLAUDE_PROJECT_DIR" || exit 0
[ -d tools/lint ] && [ -f go.mod ] || exit 0
rel=${file#"$CLAUDE_PROJECT_DIR"/}
findings=$(go run ./tools/lint 2>/dev/null | grep -F "$rel:" || true)
if [ -n "$findings" ]; then
  echo "Lint findings in $rel — fix them now:" >&2
  echo "$findings" >&2
  exit 2
fi
exit 0
