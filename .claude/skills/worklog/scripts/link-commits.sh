#!/usr/bin/env bash
set -uo pipefail
cd "$(git rev-parse --show-toplevel)" || exit 1
. "$(dirname "$0")/lib.sh"
map=""
for id in $(decision_ids); do
  hashes=$(git log --reverse --grep="^Decision: $id$" --format='`%h`' 2>/dev/null | paste -sd, - | sed 's/,/, /g')
  map+="$id=${hashes:-pending};"
done
awk -v map="$map" '
  BEGIN { n = split(map, pairs, ";"); for (i = 1; i <= n; i++) { split(pairs[i], kv, "="); if (kv[1] != "") h[kv[1]] = kv[2] } }
  /^### Example/ { in_example = 1; cur = "" }
  /^## /         { in_example = 0 }
  /^### D[0-9]+\. / && !in_example && $0 !~ /Title of the decision/ { match($0, /D[0-9]+/); cur = substr($0, RSTART, RLENGTH) }
  /^- \*\*Commits:\*\*/ && cur != "" { print "- **Commits:** " h[cur]; cur = ""; next }
  { print }
' "$worklog_file" > "$worklog_file.tmp" && mv "$worklog_file.tmp" "$worklog_file"
git --no-pager diff --stat -- "$worklog_file"
