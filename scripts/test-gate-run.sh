#!/usr/bin/env bash
# Usage: test-gate-run.sh — self-test of gate-run.sh against a throwaway origin, lock and log directory.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export HOME="$tmp/home" GATE_LOCK="$tmp/lock" GATE_LOG_DIR="$tmp/logs"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.invalid GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.invalid
unset GATE_LOCK_HELD
gr="$here/gate-run.sh"

fails=0
ok() { echo "ok   - $1"; }
bad() { echo "FAIL - $1"; fails=$((fails + 1)); }
expect() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected '$2', got '$3')"; fi; }
run() { out=$("$@" 2>"$tmp/err") && rc=0 || rc=$?; }

git init -q --bare -b master "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$tmp/src" 2>/dev/null
cd "$tmp/src"
cat > gate.sh <<'GATE'
#!/usr/bin/env bash
echo "gate ran with '${1:-}'"
exit "$(cat code)"
GATE
chmod +x gate.sh
echo 0 > code
git add . && git commit -q -m base && git push -q origin master
git checkout -q -b red && echo 7 > code && git commit -q -am red && git push -q origin red
git checkout -q -b behind master~0 && git commit -q --allow-empty -m behind
git checkout -q master && git commit -q --allow-empty -m ahead && git push -q origin master
git checkout -q behind && git push -q origin behind
git clone -q "$tmp/origin.git" "$tmp/repo" 2>/dev/null
cd "$tmp"

run "$gr" "$tmp/repo" master
expect "a passing gate exits 0" 0 "$rc"
[[ "$out" == "repo master "*" exit=0 "*"log=$tmp/logs/repo-"*" sha256="* ]] && ok "it prints the record line" \
  || bad "it prints the record line ($out)"
log=${out#*log=}; log=${log%% *}
grep -q "gate ran with ''" "$log" && ok "the log holds the gate's output" || bad "the log holds the gate's output"
if command -v shasum > /dev/null 2>&1; then hash=$(shasum -a 256 "$log"); else hash=$(sha256sum "$log"); fi
hash=${hash%% *}
expect "the printed sha256 is the log's" "$hash" "${out##*sha256=}"
expect "the worktree is removed" "" "$(ls "$tmp/repo/.claude/worktrees" 2>/dev/null)"

git -C "$tmp/src" checkout -q red && git -C "$tmp/src" merge -q --no-edit master && git -C "$tmp/src" push -q origin red
run "$gr" "$tmp/repo" red
expect "the gate's own exit code is kept" 7 "$rc"
[[ "$out" == *" exit=7 "* ]] && ok "the line names the exit code" || bad "the line names the exit code ($out)"

run "$gr" "$tmp/repo" master --quick
expect "--quick passes --quick to gate.sh" 0 "$rc"
[[ "$out" == *" exit=0 quick "* ]] && ok "the line marks a quick run" || bad "the line marks a quick run ($out)"
log=${out#*log=}; log=${log%% *}
grep -q "gate ran with '--quick'" "$log" && ok "gate.sh got --quick" || bad "gate.sh got --quick"

run "$gr" "$tmp/repo" behind
expect "a branch without master merged is refused" 1 "$rc"
grep -q "merge master first" "$tmp/err" && ok "it says to merge master" || bad "it says to merge master"

run "$gr" "$tmp/repo" nosuch
expect "an unknown branch is refused" 1 "$rc"

run "$gr" "$tmp/repo"
expect "a missing argument is a usage error" 64 "$rc"

[ ! -e "$tmp/home/.local/state/gate" ] && ok "only GATE_LOG_DIR and GATE_LOCK are used" \
  || bad "only GATE_LOG_DIR and GATE_LOCK are used"

if [ "$fails" -eq 0 ]; then echo "all passed"; else echo "$fails failed"; exit 1; fi
