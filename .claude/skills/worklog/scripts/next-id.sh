#!/usr/bin/env bash
cd "$(git rev-parse --show-toplevel)" || exit 1
. "$(dirname "$0")/lib.sh"
last=$(decision_ids | sed 's/D//' | sort -n | tail -1)
echo "D$(( ${last:-0} + 1 ))"
