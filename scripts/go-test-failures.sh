#!/usr/bin/env bash
# Summarise the log of a failed `go test`: first every failing package, test and
# panic, then a bounded extract for each of them.
#
# Usage: scripts/go-test-failures.sh <log file>
#
# A failing package prints the standard output of all its tests, passing ones
# included, ahead of or between its verdicts: cutting the log at N lines shows
# that output and not the failure. awk reads the file to the end and bounds what
# it prints itself, because a `| head` would kill it with SIGPIPE.
set -euo pipefail

awk '
function clip(s) { return length(s) > 300 ? substr(s, 1, 300) " [...]" : s }

# A t.Fatal is the last line of its test, a panic message or a compile error the
# first of its block: a long block keeps both ends.
function extract(from, to, head, tail,   i) {
  for (i = from; i <= to; i++) {
    if (to - from + 1 > head + tail && i == from + head) {
      detail("  [... " (to - from + 1 - head - tail) " lines ...]")
      i = to - tail
      continue
    }
    detail("  " clip(line[i]))
  }
}
function detail(s) { if (++printed <= 120) details = details s "\n" }
function summary(s) { if (++failures <= 40) heads = heads clip(s) "\n" }

function close_block() {
  if (kind == "test") extract(start, NR - 1, 5, 15)
  if (kind == "panic") extract(start, NR - 1, 20, 0)
  # A program may print a "# title" too: kept only if a build did fail.
  if (kind == "build") { nb++; build_from[nb] = start; build_to[nb] = NR - 1 }
  kind = ""
}
function open_block(k) { close_block(); kind = k; start = NR }

{ line[NR] = $0 }

/^(ok  |\?   )/ { close_block(); pkg_start = NR + 1; found = 0; next }

/^FAIL[\t ]/ {
  close_block()
  summary($0)
  if ($0 ~ /\[(build|setup) failed\]$/) broken = 1
  else if (!found) {
    # os.Exit or log.Fatal: no test verdict, the reason is at the end of the log.
    detail("  " $2 ":")
    extract(pkg_start > NR - 20 ? pkg_start : NR - 20, NR - 1, 0, 20)
  }
  pkg_start = NR + 1; found = 0
  next
}

# Not anchored: a test printing without a final newline leaves its text in front.
/--- FAIL: / { open_block("test"); summary($0); found = 1; next }

kind != "panic" && /^(panic:|fatal error:)/ { open_block("panic"); summary($0); found = 1; next }

kind != "panic" && /^# [^ ]+( \[[^ ]+\])?$/ { open_block("build"); next }

kind == "test" && !/^    / { close_block() }

# The next package may print right after a compile error.
kind == "build" && NR > start + 1 && !/^[\t ]|\.go:[0-9]|^(vet|link|collect2):|ld: |^too many errors/ { close_block() }

BEGIN { pkg_start = 1 }

END {
  NR++
  close_block()
  if (broken) for (b = 1; b <= nb; b++) extract(build_from[b], build_to[b], 20, 0)
  if (!failures) { detail("  no FAIL line in the log, its end:"); extract(NR > 20 ? NR - 20 : 1, NR - 1, 0, 20) }
  printf "%s", heads
  if (failures > 40) print "[... " (failures - 40) " more failures ...]"
  print ""
  printf "%s", details
  if (printed > 120) print "  [... " (printed - 120) " more lines ...]"
}
' "$1"
