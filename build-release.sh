#!/bin/sh
# Build release Musehood Go untuk semua platform (cross-compile).
#
# 1. Build frontend sekali (hasilnya di-embed ke binary Go).
# 2. Cross-compile binary Go untuk semua pasangan GOOS/GOARCH dari
#    `go tool dist list` (CGO_ENABLED=0, tanpa dependensi eksternal).
# 2b. Kompres binary dengan UPX bila `upx` terpasang (opsional).
#    Hanya target yang lolos `upx -t` yang tetap terkompres; target
#    yang formatnya tidak didukung UPX (Mach-O, AIX, Plan9, sebagian
#    BSD dan arch) memakai binary asli. Atur mode lewat UPX_ARGS,
#    mis. UPX_ARGS="--best --lzma" (lebih kecil, lebih lama).
# 3. Kemas tiap binary menjadi arsip yang bisa dibuka pengguna:
#    windows -> .zip, platform lain -> .tar.gz (isi: binary musehood-go).
# 4. Verifikasi tiap arsip bisa dibuka (unzip -t / tar -tzf) dan binary
#    host hasil ekstrak bisa jalan (--version). Arsip yang gagal dibuka
#    membuat skrip gagal (exit != 0) — jangan rilis arsip rusak.
#
# Output: dist/<os>-<arch>/musehood-go (`.exe` untuk windows) +
#         dist/archives/musehood-go-<os>-<arch>.tar.gz|.zip
# Log lengkap: dist/build-release.log
# Platform yang WAJIB berhasil: linux/amd64, linux/arm64, darwin/amd64,
# darwin/arm64, windows/amd64, windows/arm64.
# Pasangan yang bukan executable mandiri (js/wasm, wasip1/wasm) dilewati.
#
# Cara pakai:
#   ./build-release.sh
#   VERSION=v1.12.0 ./build-release.sh
set -eu

cd "$(dirname "$0")"
if [ -d /home/hatch/go-toolchain/go/bin ]; then
    PATH="/home/hatch/go-toolchain/go/bin:$PATH"
fi
export PATH
export GOPROXY=off GOFLAGS=-mod=mod GOTOOLCHAIN=local CGO_ENABLED=0
export GOMAXPROCS="${GOMAXPROCS:-2}"

# 1. Frontend (sekali).
(
    cd frontend
    npm ci --no-audit --no-fund
    npm run build
)

# 2. Cross-compile semua platform.
mkdir -p dist
LOG="dist/build-release.log"
: > "$LOG"
OK=0
FAIL=0
SKIP=0
REQ_FAIL=""
for pair in $(go tool dist list); do
    os="${pair%/*}"
    arch="${pair#*/}"
    case "$pair" in
        js/wasm|wasip1/wasm)
            echo "SKIP $pair (bukan executable mandiri, butuh runtime JS/WASI)" | tee -a "$LOG"
            SKIP=$((SKIP+1))
            continue
            ;;
    esac
    out="dist/${os}-${arch}/musehood-go"
    case "$os" in
        windows) out="${out}.exe" ;;
    esac
    mkdir -p "dist/${os}-${arch}"
    if GOOS="$os" GOARCH="$arch" go build -ldflags "-X main.version=${VERSION:-dev}" -o "$out" . 2>>"$LOG"; then
        echo "OK   $pair -> $out ($(stat -c%s "$out") byte)" | tee -a "$LOG"
        OK=$((OK+1))
    else
        echo "FAIL $pair (detail di $LOG)" | tee -a "$LOG"
        rm -f "$out"
        FAIL=$((FAIL+1))
        case "$pair" in
            linux/amd64|linux/arm64|darwin/amd64|darwin/arm64|windows/amd64|windows/arm64)
                REQ_FAIL="$REQ_FAIL $pair" ;;
        esac
    fi
done
echo "---" | tee -a "$LOG"
echo "OK=$OK FAIL=$FAIL SKIP=$SKIP" | tee -a "$LOG"
if [ -n "$REQ_FAIL" ]; then
    echo "ERROR: platform wajib gagal:$REQ_FAIL — rilis dibatalkan (lihat $LOG)" | tee -a "$LOG" >&2
    exit 1
fi
if [ "$FAIL" -gt 0 ]; then
    echo "PERINGATAN: $FAIL platform gagal (lihat $LOG)" >&2
fi

# 2b. Kompres binary dengan UPX (opsional, tidak menggagalkan build).
UPX_OK=0
UPX_SKIP=0
if command -v upx >/dev/null 2>&1; then
    for d in dist/*/; do
        name="$(basename "$d")"
        [ "$name" = "archives" ] && continue
        bin="$d/musehood-go"
        [ -f "$bin" ] || bin="$d/musehood-go.exe"
        [ -f "$bin" ] || continue
        cp "$bin" "$bin.orig"
        # shellcheck disable=SC2086 # UPX_ARGS memang dipecah per kata
        if upx ${UPX_ARGS:-} "$bin" >>"$LOG" 2>&1 && upx -t "$bin" >>"$LOG" 2>&1; then
            echo "UPX OK   $name ($(stat -c%s "$bin.orig") -> $(stat -c%s "$bin") byte)" | tee -a "$LOG"
            rm -f "$bin.orig"
            UPX_OK=$((UPX_OK+1))
        else
            mv "$bin.orig" "$bin"
            echo "UPX SKIP $name (format tidak didukung atau uji gagal; binary asli dipakai)" | tee -a "$LOG"
            UPX_SKIP=$((UPX_SKIP+1))
        fi
    done
else
    echo "UPX SKIP: perintah upx tidak ditemukan; binary dibiarkan apa adanya" | tee -a "$LOG" >&2
fi
echo "UPX_OK=$UPX_OK UPX_SKIP=$UPX_SKIP" | tee -a "$LOG"

# 3. Kemas arsip per platform + verifikasi bisa dibuka.
ROOT="$PWD"
mkdir -p dist/archives
ARC_OK=0
ARC_FAIL=0
for d in dist/*/; do
    name="$(basename "$d")"
    [ "$name" = "archives" ] && continue
    bin="$d/musehood-go"
    [ -f "$bin" ] || bin="$d/musehood-go.exe"
    [ -f "$bin" ] || continue
    case "$name" in
        windows-*)
            arc="dist/archives/musehood-go-${name}.zip"
            rm -f "$arc"
            (cd "$d" && zip -q -X "$ROOT/$arc" "$(basename "$bin")")
            ;;
        *)
            arc="dist/archives/musehood-go-${name}.tar.gz"
            rm -f "$arc"
            tar -czf "$arc" -C "$d" "$(basename "$bin")"
            ;;
    esac
    # 4a. Uji buka arsip — gagal dibuka = gagal rilis.
    if case "$arc" in
        *.zip)    unzip -t -qq "$arc" >/dev/null 2>&1 ;;
        *.tar.gz) tar -tzf "$arc" >/dev/null 2>&1 ;;
    esac; then
        echo "ARSIP OK   $arc ($(stat -c%s "$arc") byte)" | tee -a "$LOG"
        ARC_OK=$((ARC_OK+1))
    else
        echo "ARSIP GAGAL DIBUKA: $arc" | tee -a "$LOG" >&2
        ARC_FAIL=$((ARC_FAIL+1))
    fi
done
echo "ARSIP_OK=$ARC_OK ARSIP_FAIL=$ARC_FAIL" | tee -a "$LOG"
if [ "$ARC_FAIL" -gt 0 ]; then
    echo "ERROR: $ARC_FAIL arsip gagal dibuka — perbaiki sebelum rilis" >&2
    exit 1
fi

# 4b. Uji ekstrak + jalankan binary host dari arsipnya.
HOST_OS="$(go env GOOS)"
HOST_ARCH="$(go env GOARCH)"
HOST_ARC="dist/archives/musehood-go-${HOST_OS}-${HOST_ARCH}.tar.gz"
case "$HOST_OS" in
    windows) HOST_ARC="dist/archives/musehood-go-${HOST_OS}-${HOST_ARCH}.zip" ;;
esac
if [ -f "$HOST_ARC" ]; then
    TMPD="$(mktemp -d)"
    case "$HOST_ARC" in
        *.zip)    unzip -q "$HOST_ARC" -d "$TMPD" ;;
        # --no-same-owner: arsip menyimpan uid/gid pemilik build
        # (root:nogroup); di VM ini chown ke gid itu ditolak
        # ("Operation not permitted") sehingga ekstrak gagal walau
        # arsipnya sehat. Pemilik file tidak relevan untuk uji jalan.
        *.tar.gz) tar --no-same-owner -xzf "$HOST_ARC" -C "$TMPD" ;;
    esac
    HOST_BIN="$TMPD/musehood-go"
    [ -f "$HOST_BIN" ] || HOST_BIN="$TMPD/musehood-go.exe"
    chmod +x "$HOST_BIN"
    GOT="$("$HOST_BIN" --version)"
    echo "UJI HOST: $HOST_ARC -> $GOT" | tee -a "$LOG"
    rm -rf "$TMPD"
    case "$GOT" in
        *"${VERSION:-dev}"*) ;;
        *) echo "ERROR: versi binary host tidak cocok: $GOT (harap ${VERSION:-dev})" >&2; exit 1 ;;
    esac
fi

# 5. SHA256SUMS.txt untuk semua arsip + binary polos (dirujuk
# README/docs/deployment dan dipakai verifikasi unduhan).
SUMS="dist/archives/SHA256SUMS.txt"
: > "$SUMS"
for arc in dist/archives/musehood-go-*.tar.gz dist/archives/musehood-go-*.zip; do
    [ -f "$arc" ] || continue
    (cd dist/archives && sha256sum "$(basename "$arc")") >> "$SUMS"
done
for d in dist/*/; do
    name="$(basename "$d")"
    [ "$name" = "archives" ] && continue
    bin="$d/musehood-go"
    [ -f "$bin" ] || bin="$d/musehood-go.exe"
    [ -f "$bin" ] || continue
    (cd "$d" && sha256sum "$(basename "$bin")" | sed "s|  .*|  musehood-go-$name$( [ "${bin##*.}" = "exe" ] && echo .exe )|") >> "$SUMS"
done
echo "SHA256SUMS: $SUMS ($(wc -l < "$SUMS") entri)" | tee -a "$LOG"
