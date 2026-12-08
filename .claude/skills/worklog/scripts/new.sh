#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
. "$(dirname "$0")/lib.sh"
title=${1:?usage: new.sh "Decision title" [day]}
day=${2:-1}
id=$("$(dirname "$0")/next-id.sh")
block=$(printf '%s\n' \
  "### $id. $title" \
  "" \
  "- **When:** day $day" \
  "- **Area:** " \
  "- **Context:** " \
  "- **Options considered:** " \
  "- **Choice:** " \
  "- **Why:** " \
  "- **Agent's role:** TODO(me)" \
  "- **Commits:** pending" \
  "- **Looking back:** —")
tmp=$(mktemp)
anchor=""
grep -q '^### Example' "$worklog_file" && anchor='^### Example'
[ -z "$anchor" ] && grep -q '^## Anything else' "$worklog_file" && anchor='^## Anything else'
if [ -n "$anchor" ]; then
  BLOCK="$block" awk -v anchor="$anchor" '$0 ~ anchor && !done { print ENVIRON["BLOCK"]; print ""; done = 1 } { print }' "$worklog_file" > "$tmp"
else
  { cat "$worklog_file"; echo; echo "$block"; } > "$tmp"
fi
mv "$tmp" "$worklog_file"
echo "$id"
