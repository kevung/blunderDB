#!/usr/bin/env bash
# Run by hand: scripts/po-normalise-flags_test.sh
set -euo pipefail

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

printf '%s\n' \
  '#, fuzzy, python-brace-format' \
  '#, fuzzy, python-format' \
  '#, python-brace-format' \
  '#, no-python-format, python-format' \
  '#, fuzzy, no-python-brace-format, python-brace-format' \
  '#, fuzzy' \
  'msgstr "a, python-format b"' >"$tmp"
"$(dirname "$0")/po-normalise-flags.sh" "$tmp"
diff - "$tmp" <<'WANT'
#, fuzzy, no-python-brace-format
#, fuzzy, no-python-format
#, no-python-brace-format
#, no-python-format
#, fuzzy, no-python-brace-format
#, fuzzy
msgstr "a, python-format b"
WANT
echo ok
