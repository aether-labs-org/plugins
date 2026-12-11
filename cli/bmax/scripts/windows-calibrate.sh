#!/usr/bin/env bash
# windows-calibrate.sh - what one process costs on this machine, and what bmax costs in it.
#
# Why: bmax is slow on Windows with Git Bash "on every tool call, at the end of every turn, on commit and push", and the
# cost of an MSYS2 fork cannot be reproduced in a container. This script measures it where it happens, so that a change of the
# wrapper or of the hooks is judged by numbers: run it before the 0.6.0 release (the old binary) and after (the new one),
# on the same machine, with nothing else running.
#
# How (Git Bash on Windows; it also runs on Linux and macOS, where the Windows-only row says n/a):
#   cd <a repository with a bmax harness: .agents/bin/bmax and .agents/bmax.yml>
#   bash <path to>/windows-calibrate.sh            # 20 samples per row
#   bash <path to>/windows-calibrate.sh -n 50      # more samples, a steadier median
# Send back the whole output (it is a few lines of "label<TAB>median ms", plus the machine and tool versions).
#
# It changes nothing in the repository (a first ./mvnw -v may download Maven into ~/.m2), apart from the evidence `bmax gate fast` stores under .agents/run/ (run with BMAX_FRESH=1, so
# a reused PASS does not stand in for the run). The gate and the
# count of untracked files are measured once: they are the rows that grow with the repository.
set -u

n=20
while getopts n: opt; do
  case $opt in
    n) n=$OPTARG ;;
    *) echo "usage: $0 [-n samples]" >&2; exit 64 ;;
  esac
done
case $n in '' | *[!0-9]* | 0) echo "calibrate: -n needs a positive integer" >&2; exit 64 ;; esac

if [ ! -f .agents/bin/bmax ] || [ ! -f .agents/bmax.yml ]; then
  echo "calibrate: run it from the root of a repository that has a bmax harness (.agents/bin/bmax and .agents/bmax.yml)" >&2
  exit 2
fi

# Microseconds. EPOCHREALTIME's decimal separator follows the locale (a comma in many): strip it either way.
if [ -n "${EPOCHREALTIME:-}" ]; then
  now_us() { local t=$EPOCHREALTIME; printf '%s' "${t//[.,]/}"; }
else
  # bash older than 5: GNU date has nanoseconds; there is nothing finer to offer on the others
  now_us() { local t; t=$(date +%s%N 2>/dev/null) || t=$(($(date +%s) * 1000000000)); printf '%s' "$((t / 1000))"; }
fi

# The find that the wrapper uses: /usr/bin/find when it exists, so that Windows' find.exe cannot stand in for it.
find_bin="find"
[ -x /usr/bin/find ] && find_bin=/usr/bin/find
true_bin=$(command -v true)
for c in /usr/bin/true /bin/true; do
  [ -x "$c" ] && { true_bin=$c; break; }
done

is_windows=0
case "$(uname -s 2>/dev/null)" in MINGW* | MSYS* | CYGWIN*) is_windows=1 ;; esac

# median_ms CMD...: run CMD n times (output discarded) and print the median in milliseconds with one decimal.
median_ms() {
  local i t0 t1 sorted mid
  local -a us=()
  for ((i = 0; i < n; i++)); do
    t0=$(now_us)
    "$@" >/dev/null 2>&1
    t1=$(now_us)
    us+=($((t1 - t0)))
  done
  mapfile -t sorted < <(printf '%s\n' "${us[@]}" | sort -n)
  mid=$((n / 2))
  if ((n % 2)); then
    t0=${sorted[$mid]}
  else
    t0=$(((sorted[mid - 1] + sorted[mid]) / 2))
  fi
  printf '%d.%d' "$((t0 / 1000))" "$(((t0 % 1000) / 100))"
}

row() { printf '%s\t%s\n' "$1" "$2"; }

payload=$(printf '{"hook_event_name":"PreToolUse","tool_name":"Read","cwd":"%s","permission_mode":"default","tool_input":{"file_path":"%s/README.md"}}' "$PWD" "$PWD")
# shellcheck disable=SC2329 # called through median_ms
pretooluse() { printf '%s' "$payload" | sh .agents/bin/bmax hook pre-tool-use; }

echo "# bmax windows-calibrate: median of $n samples, milliseconds"
row "date" "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
row "uname" "$(uname -a 2>/dev/null)"
row "bash" "${BASH_VERSION:-unknown}"
row "git" "$(git --version 2>/dev/null)"
row "bmax" "$(sh .agents/bin/bmax version 2>&1 | head -n 1)"
row "samples" "$n"
echo "# per process"
row "fork: external true (ms)" "$(median_ms "$true_bin")"
row "fork: sh -c : (ms)" "$(median_ms sh -c :)"
row "fork: git rev-parse HEAD (ms)" "$(median_ms git rev-parse HEAD)"
if [ "$is_windows" = 1 ] && command -v taskkill >/dev/null 2>&1; then
  # a pid that is not running (what bmax used to kill after every process that had already exited)
  row "taskkill on a dead pid (ms)" "$(median_ms taskkill //PID 999999 //T //F)"
else
  row "taskkill on a dead pid (ms)" "n/a"
fi
row "fork: bash -o pipefail -c true (ms)" "$(median_ms bash -o pipefail -c true)"
row "fork: find -cnewer (ms)" "$(median_ms "$find_bin" .agents/bmax.lock -cnewer .agents/bmax.yml)"
echo "# bmax"
row "wrapper: bmax version (ms)" "$(median_ms sh .agents/bin/bmax version)"
row "hook: PreToolUse, Read payload (ms)" "$(median_ms pretooluse)"
echo "# Maven (rows are n/a without the tool): mvnw 3.3.4 forks about 105 more processes per call than mvn (counted on Linux)"
if [ -f mvnw ]; then
  sh ./mvnw -v >/dev/null 2>&1 # the first call may download the distribution into ~/.m2
  row "./mvnw -v (ms)" "$(median_ms sh ./mvnw -v)"
else
  row "./mvnw -v (ms)" "n/a"
fi
if command -v mvn >/dev/null 2>&1; then
  row "mvn -v (ms)" "$(median_ms mvn -v)"
else
  row "mvn -v (ms)" "n/a"
fi
echo "# once, they grow with the repository"
t0=$(now_us)
# BMAX_FRESH=1 keeps a reused PASS from standing in for the run (an engine before 0.6.0 ignores it)
BMAX_FRESH=1 sh .agents/bin/bmax gate fast >/dev/null 2>&1
code=$?
t1=$(now_us)
row "gate fast (ms, exit $code)" "$(((t1 - t0) / 1000))"
t0=$(now_us)
untracked=$(git ls-files --others --exclude-standard 2>/dev/null | wc -l | tr -d ' ')
t1=$(now_us)
row "untracked files" "$untracked"
row "git ls-files --others (ms)" "$(((t1 - t0) / 1000))"
exit 0
