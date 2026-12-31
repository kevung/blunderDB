#!/usr/bin/env bash
#
# po-normalise-flags.sh <file.po>... — turn msgmerge's python-format and
# python-brace-format flags into their `no-` form, leaving every other flag
# (`fuzzy` above all) where it is. Called by doc-po-update.sh.

set -euo pipefail

sed -i -E '/^#,/{
  s/, (no-)?python-format\b/, no-python-format/g
  s/, (no-)?python-brace-format\b/, no-python-brace-format/g
  :dup
  s/(, no-python(-brace)?-format)(,.*)?\1(,|$)/\1\3\4/
  t dup
}' "$@"
