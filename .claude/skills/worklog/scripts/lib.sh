#!/usr/bin/env bash
worklog_file=.worklog/README.md

decision_ids() {
  awk '
    /^### Example/ { skip = 1; next }
    /^## /         { skip = 0 }
    skip           { next }
    /^### D[0-9]+\. / && $0 !~ /Title of the decision/ { match($0, /D[0-9]+/); print substr($0, RSTART, RLENGTH) }
  ' "${1:-$worklog_file}"
}

decision_block() {
  awk -v id="$1" '
    $0 ~ "^### "id"\\. " && $0 !~ /Title of the decision/ { on = 1; next }
    /^### |^## |^---/ { on = 0 }
    on
  ' "${2:-$worklog_file}"
}
