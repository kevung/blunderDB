#!/usr/bin/env bash
# Run by hand: scripts/go-test-failures_test.sh
# Real `go test` logs, from a throwaway module with one package per way to fail.
set -euo pipefail

script="$(cd "$(dirname "$0")" && pwd)/go-test-failures.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"
mkdir asserts panics builds exits passes
printf 'module demo\n\ngo 1.26.0\n' >go.mod

cat >asserts/a_test.go <<'GO'
package asserts

import (
	"fmt"
	"testing"
)

func TestNoisyPass(t *testing.T) {
	for i := 0; i < 5000; i++ {
		fmt.Println("noise", i)
	}
}

func TestRed(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		for i := 0; i < 50; i++ {
			t.Log("step", i)
		}
		fmt.Print("no newline")
		t.Fatal("the reason")
	})
}
GO
cat >panics/a_test.go <<'GO'
package panics

import "testing"

func TestPanics(t *testing.T) { panic("the panic") }
GO
cat >builds/a_test.go <<'GO'
package builds

import "testing"

func TestBuild(t *testing.T) { undefinedName() }
GO
cat >exits/a_test.go <<'GO'
package exits

import (
	"fmt"
	"os"
	"testing"
)

func TestExits(t *testing.T) { fmt.Println("the last words"); os.Exit(3) }
GO
cat >passes/a_test.go <<'GO'
package passes

import "testing"

func TestPasses(t *testing.T) {}
GO

env -u GIT_DIR go test ./... >log 2>&1 && { echo "the demo module should fail" >&2; exit 1; }
"$script" log >out

status=0
want() { grep -qE -- "$1" "$2" || { echo "missing: $1" >&2; status=1; }; }
# The summary is what comes before the first empty line.
sed '/^$/q' out >summary
for p in asserts panics builds exits; do want "^FAIL.demo/$p" summary; done
want '--- FAIL: TestRed/sub' summary
want '--- FAIL: TestPanics' summary
want '^panic: the panic' summary
want 'a_test.go:[0-9]+: the reason' out
want 'undefined: undefinedName' out
want 'the last words' out
if grep -qE 'noise|demo/passes' out; then echo "output of passing tests shown" >&2; status=1; fi
if [ "$(wc -l <out)" -gt 161 ]; then echo "extract not bounded" >&2; status=1; fi
[ "$status" -eq 0 ] || { cat out >&2; exit 1; }
echo ok
