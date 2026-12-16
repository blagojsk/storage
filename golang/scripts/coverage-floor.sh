#!/usr/bin/env sh
# Runs the whole test suite with the race detector and fails when any package's statement coverage
# is below the floor (90% by default - the line floor the Java modules had). Coverage is per
# package, deliberately: one merged number would let a well-covered core hide an untested adapter.
#
#   golang/scripts/coverage-floor.sh            # floor 90
#   COVERAGE_FLOOR=95 golang/scripts/coverage-floor.sh
#
# Writes golang/coverage.out for `go tool cover -html=coverage.out`.
set -eu

floor="${COVERAGE_FLOOR:-90.0}"
cd "$(dirname "$0")/.."

log="$(mktemp)"
trap 'rm -f "$log"' EXIT

if ! go test -race -count=1 -coverprofile=coverage.out ./... >"$log" 2>&1; then
    cat "$log"
    echo "coverage-floor: the tests failed" >&2
    exit 1
fi
cat "$log"

awk -v floor="$floor" '
    /^ok[ \t]/ && /coverage: [0-9.]+% of statements/ {
        package = $2
        match($0, /coverage: [0-9.]+%/)
        percent = substr($0, RSTART + 10, RLENGTH - 11) + 0
        seen++
        if (percent < floor) {
            printf "coverage-floor: %s is at %.1f%%, below the %.1f%% floor\n", package, percent, floor > "/dev/stderr"
            failed = 1
        } else {
            printf "coverage-floor: %s is at %.1f%% (floor %.1f%%)\n", package, percent, floor
        }
    }
    END {
        if (seen == 0) {
            print "coverage-floor: no package reported a coverage figure" > "/dev/stderr"
            exit 1
        }
        exit failed
    }
' "$log"
