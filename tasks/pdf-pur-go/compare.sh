#!/usr/bin/env bash
# Renders every comparison case both ways — the WebKitGTK print of the HTML
# page (the reference) and the pure Go PDF — then scores and pictures the
# difference page by page. Usage: compare.sh OUT FONTDIR [cases,comma,separated]
# FONTDIR holds sans.ttf, sans-bold.ttf, sans-italic.ttf, mono-bold.ttf,
# cjk.ttf, archive.ttf (see ETUDE.md); OUT gets the PDFs, PNGs and scores.
set -euo pipefail
SELF=$(cd "$(dirname "$0")" && pwd)
OUT=$(realpath "$1"); FONTS=$(realpath "$2"); ONLY=${3:-}
ROOT=$(git -C "$SELF" rev-parse --show-toplevel)
mkdir -p "$OUT"
cd "$ROOT"
BLUNDERDB_PDFGO_COMPARE="$OUT" BLUNDERDB_PDFGO_FONTS="$FONTS" BLUNDERDB_PDFGO_ONLY="$ONLY" BLUNDERDB_PDFGO_ARCHIVE=${ONLY:+}${ONLY:-1} \
  go test ./pkg/blunderdb/printsheet/ -run TestPDFGoCompare -count=1 >"$OUT/go-test.log" 2>&1 || { grep -E '^(FAIL|---)|panic|_test.go' "$OUT/go-test.log" | head; exit 1; }
BIN="$OUT/sheetpdf.test"
[ -x "$BIN" ] || (cd internal/gui && go test -c -tags production,webkit2_41,sheetpdftest -o "$BIN" .)
# REUSE_REF=1 keeps the reference PDFs already in OUT: only the pure Go side
# is drawn again, the iteration loop of ETUDE.md.
for html in "$OUT"/*.html; do
  [ -z "${REUSE_REF:-}" ] || break
  name=$(basename "$html" .html)
  [ -z "$ONLY" ] || [[ ",$ONLY,archive," == *",$name,"* ]] || continue
  # The body size the script chose, written white on white where the text
  # extraction reads it and the eye and the raster do not.
  ref="$OUT/$name.ref.html"
  sed 's#</style>#.sheet[data-fs]::after { content: "FS=" attr(data-fs) " "; position: absolute; left: 0; top: 0; font-size: 2pt; color: \#fff }</style>#' "$html" >"$ref"
  start=$(date +%s%N)
  (cd internal/gui && BLUNDERDB_SHEETPDF_PAGES="$ref" "$BIN" -test.run TestSheetPDF >"$OUT/$name.webkit.log" 2>&1) || { echo "webkit $name failed"; tail -5 "$OUT/$name.webkit.log"; }
  echo $(( ($(date +%s%N) - start) / 1000000 )) >"$OUT/$name.webkit.ms"
  mv "$OUT/$name.ref.pdf" "$OUT/$name-ref.pdf" 2>/dev/null || echo "no reference for $name"
done
python3 -I "$SELF/diff.py" "$OUT" ${ONLY:+--only "$ONLY,archive"}
