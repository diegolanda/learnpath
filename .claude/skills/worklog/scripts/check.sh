#!/usr/bin/env bash
set -uo pipefail
cd "$(git rev-parse --show-toplevel)" || exit 1
. "$(dirname "$0")/lib.sh"
final=${1:-}
[ -f "$worklog_file" ] || { echo "worklog ✗ $worklog_file missing" >&2; exit 1; }
errors=0
err() { echo "worklog ✗ $*" >&2; errors=$((errors+1)); }

while IFS= read -r heading; do
  [ -z "$heading" ] && continue
  echo "$heading" | grep -qE '^### D[0-9]+\. [^ ]' || { err "malformed heading '$heading' — use '### D4. Short title'"; continue; }
  title=$(echo "$heading" | sed -E 's/^### D[0-9]+\. *//')
  [ "${#title}" -gt 80 ] && err "title too long (max 80): '$title'"
  [ "$(echo "$title" | wc -w)" -lt 3 ] && err "title too vague (min 3 words): '$title'"
done < <(awk '/^### Example/ { skip = 1 } /^## / { skip = 0 } !skip && /^### D[0-9]/ && $0 !~ /Title of the decision/' "$worklog_file")

ids=$(decision_ids)
dupes=$(echo "$ids" | sort | uniq -d)
[ -n "$dupes" ] && err "duplicate ids: $dupes"
expected=1
for id in $ids; do
  [ "$id" = "D$expected" ] || { err "ids must be sequential: found $id, expected D$expected"; break; }
  expected=$((expected+1))
done

for id in $ids; do
  block=$(decision_block "$id")
  for f in "When" "Area" "Context" "Options considered" "Choice" "Why" "Agent's role" "Commits" "Looking back"; do
    echo "$block" | grep -q "^- \*\*$f:\*\*" || err "$id missing field '$f'"
  done
  for f in "Area" "Context" "Options considered" "Choice" "Why"; do
    echo "$block" | grep -qE "^- \*\*$f:\*\* *$" && err "$id has an empty '$f'"
  done
  echo "$block" | grep -qE '^- \*\*When:\*\* day [1-5] *$' || err "$id 'When' must be 'day 1' … 'day 5'"
  options=$(echo "$block" | sed -nE 's/^- \*\*Options considered:\*\* *//p')
  [ "$(echo "$options" | awk -F';' '{print NF}')" -ge 2 ] || err "$id needs at least two options, separated by ';'"
  if [ "$final" = "--final" ]; then
    echo "$block" | grep -qE 'TODO\(me\)' && err "$id 'Agent's role' still has TODO(me)"
    echo "$block" | grep -qE '^- \*\*Looking back:\*\* *(—|-)? *$' && err "$id 'Looking back' is empty"
    if git rev-parse -q --verify HEAD >/dev/null; then
      tagged=$(git log --grep="^Decision: $id$" --format=%h)
      [ -z "$tagged" ] && err "$id has no commit tagged 'Decision: $id'"
      listed=$(echo "$block" | sed -nE 's/^- \*\*Commits:\*\* *//p')
      for h in $tagged; do
        echo "$listed" | grep -q "$h" || err "$id 'Commits' is missing $h (run link-commits.sh)"
      done
    fi
  fi
done

if [ "$final" = "--final" ]; then
  grep -q '^### Example' "$worklog_file" && err "delete the template example before submitting"
  grep -q 'Title of the decision' "$worklog_file" && err "delete the empty template block before submitting"
  grep -qE '^\| Stack you built in \| *\|' "$worklog_file" && err "fill the 'About your build' table"
  [ "$(wc -l < "$worklog_file")" -gt 200 ] && err "keep the log under 200 lines (now $(wc -l < "$worklog_file"))"
fi
[ "$errors" -eq 0 ] || exit 1