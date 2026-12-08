#!/usr/bin/env bash
input=$(cat)
block() { echo "Blocked by repo policy: $1" >&2; exit 2; }
echo "$input" | grep -qE 'git[^"]*commit[^"]*(--no-verify|[[:space:]]-n([[:space:]]|"|$))' && block "commits must pass the git hooks; fix the failure instead of skipping it"
echo "$input" | grep -qE 'git[^"]*commit[^"]*--amend' && block "history is reviewed; make a new commit instead of amending"
echo "$input" | grep -qE 'git[^"]*push[^"]*(--force|[[:space:]]-f([[:space:]]|"|$))' && block "never force-push"
echo "$input" | grep -qE 'git[^"]*(rebase|filter-branch|reset[^"]*--hard)' && block "never rewrite history"
hooks_msg="the git hooks are part of the deterministic layer; ask the user to change them"
echo "$input" | grep -qE 'core\.hooksPath=|--unset[^"]*core\.hooksPath' && block "$hooks_msg"
echo "$input" | grep -E 'core\.hooksPath[[:space:]]+[^"[:space:]]' | grep -qvE 'core\.hooksPath[[:space:]]+\.githooks([[:space:]]|"|;|&|$)' && block "$hooks_msg"
echo "$input" | grep -qE '>[[:space:]]*(\./)?\.githooks/|tee[^"|;&]*\.githooks/' && block "$hooks_msg"
echo "$input" | grep -qE '(^|[[:space:];&|"(])(rm|mv|unlink)[[:space:]][^"|;&]*\.githooks|chmod[^"|;&]*-x[^"|;&]*\.githooks' && block "$hooks_msg"
echo "$input" | grep -qE '(cat|less|head|tail|source|\.)[[:space:]]+[^"]*\.env' && block "never read .env files"
exit 0
