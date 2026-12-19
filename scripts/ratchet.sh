#!/usr/bin/env bash
# Ratchet Musehood Go: baseline hanya boleh membaik.
# Pakai: bash scripts/ratchet.sh [--lines-only] [coverage.txt]
# Gagal (exit 1) bila: file .go baru melewati maxlines, file baseline
# bertambah baris, coverage di bawah baseline, atau skrip tes/frontend
# masih merujuk rute/dialog fitur yang sudah dihapus.
set -u
cd "$(dirname "$0")/.." || exit 2
BASELINE="scripts/ratchet-baseline.txt"
LINES_ONLY=0
COVERAGE_FILE=""
for arg in "$@"; do
  case "$arg" in
    --lines-only) LINES_ONLY=1 ;;
    *) COVERAGE_FILE="$arg" ;;
  esac
done
fail=0
maxlines=$(awk '$1=="maxlines"{print $2}' "$BASELINE")
[ -z "$maxlines" ] && maxlines=1900
declare -A base
while read -r kind path lines; do
  [ "$kind" = "file" ] && base["$path"]="$lines"
done < "$BASELINE"
while IFS= read -r f; do
  rel="${f#./}"
  n=$(wc -l < "$f")
  if [ -n "${base[$rel]:-}" ]; then
    if [ "$n" -gt "${base[$rel]}" ]; then
      echo "RATCHET GAGAL: $rel $n baris > baseline ${base[$rel]}"
      fail=1
    fi
  elif [ "$n" -gt "$maxlines" ]; then
    echo "RATCHET GAGAL: $rel $n baris > batas $maxlines (file baru)"
    fail=1
  fi
done <<EOF
$(find . -name "*.go" -not -path "./vendor/*" -not -path "./frontend/node_modules/*" -not -path "./frontend/build/*")
EOF
if [ "$LINES_ONLY" -eq 0 ] && [ -n "$COVERAGE_FILE" ]; then
  base_cov=$(awk '$1=="coverage"{print $2}' "$BASELINE")
  cov=$(grep -E "^total:" "$COVERAGE_FILE" | awk '{print $NF}' | tr -d '%')
  if [ -z "$cov" ] && grep -q "^mode:" "$COVERAGE_FILE"; then
    # Profil mentah -coverprofile tidak punya baris total: hitung
    # sendiri dari blok (statements tercakup / total statements).
    cov=$(awk 'NR>1 { n=$2; c=$3; tot+=n; if (c>0) cov+=n } END { if (tot>0) printf "%.1f", cov*100/tot }' "$COVERAGE_FILE")
  fi
  if [ -z "$cov" ]; then
    echo "RATCHET GAGAL: total coverage tidak ditemukan di $COVERAGE_FILE"
    fail=1
  elif awk -v a="$cov" -v b="$base_cov" 'BEGIN{exit !(a < b)}'; then
    echo "RATCHET GAGAL: coverage $cov% < baseline $base_cov%"
    fail=1
  else
    echo "coverage $cov% >= baseline $base_cov% OK"
  fi
fi
# Fitur yang dihapus (rantai prompt, uji A/B, debat, voting, peserta
# ruang, Tanya Progres) tidak boleh
# dirujuk lagi oleh skrip tes atau frontend: rujukan basi membuat suite
# browser gagal di rute/dialog yang sudah tidak ada. Hapusan fitur
# berikutnya wajib menambah polanya di sini dalam commit yang sama.
stale_refs=$(grep -RInE '/api/chains|/api/abtest|/api/progress|/participants|abTest(Button|Dialog)|debate(Button|Dialog)|voteButton|authorSelect|Tanya Progres' \
  tests frontend/src --include='*.mjs' --include='*.ts' --include='*.svelte' 2>/dev/null || true)
if [ -n "$stale_refs" ]; then
  echo "RATCHET GAGAL: rujukan fitur terhapus masih ada:"
  echo "$stale_refs"
  fail=1
fi
if [ "$fail" -eq 0 ]; then
  echo "ratchet OK (batas $maxlines baris, baseline di $BASELINE)"
fi
exit "$fail"
