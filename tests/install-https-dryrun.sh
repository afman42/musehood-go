#!/bin/sh
# Tes dry-run untuk deploy/install-https.sh + integrasi --https di install.sh.
# Tidak butuh root/nginx/certbot dan tidak mengubah apa pun di sistem.
# Jalankan: sh tests/install-https-dryrun.sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
HTTPS_SH="$ROOT/deploy/install-https.sh"
INSTALL_SH="$ROOT/install.sh"
FAIL=0

ok()   { printf 'ok   %s\n' "$*"; }
bad()  { printf 'FAIL %s\n' "$*"; FAIL=1; }

expect_contains() {
    # $1 = label, $2 = teks, $3 = pola
    case "$2" in
        *"$3"*) ok "$1" ;;
        *) bad "$1 (tidak menemukan: $3)" ;;
    esac
}

expect_exit_nonzero() {
    # $1 = label, sisanya = perintah
    _label="$1"; shift
    if "$@" >/dev/null 2>&1; then
        bad "$_label (seharusnya gagal)"
    else
        ok "$_label"
    fi
}

# --- sintaks ---
bash -n "$HTTPS_SH" && ok "bash -n deploy/install-https.sh" || bad "bash -n deploy/install-https.sh"
sh -n "$INSTALL_SH" && ok "sh -n install.sh" || bad "sh -n install.sh"
if command -v shellcheck >/dev/null 2>&1; then
    shellcheck "$HTTPS_SH" && ok "shellcheck deploy/install-https.sh" || bad "shellcheck deploy/install-https.sh"
    shellcheck -s sh "$INSTALL_SH" && ok "shellcheck install.sh" || bad "shellcheck install.sh"
else
    printf 'skip shellcheck (tidak terpasang)\n'
fi

# --- dry-run mode umum ---
OUT="$(bash "$HTTPS_SH" --dry-run --domain contoh.com)"
expect_contains "dry-run umum: certbot webroot" "$OUT" "certbot certonly --webroot"
expect_contains "dry-run umum: tanpa email" "$OUT" "--register-unsafely-without-email"
expect_contains "dry-run umum: listen HTTP 80" "$OUT" "listen 80;"
expect_contains "dry-run umum: listen HTTPS 443 ssl" "$OUT" "listen 443 ssl http2;"
expect_contains "dry-run umum: redirect ke https" "$OUT" "return 301 https://"
expect_contains "dry-run umum: proxy ke aplikasi" "$OUT" "proxy_pass http://127.0.0.1:3001;"
expect_contains "dry-run umum: header WebSocket" "$OUT" 'proxy_set_header Upgrade $http_upgrade;'
expect_contains "dry-run umum: ACME challenge" "$OUT" "location /.well-known/acme-challenge/"
expect_contains "dry-run umum: pengingat TRUSTED_HOSTS" "$OUT" "TRUSTED_HOSTS"

# --- dry-run mode umum dengan email + port custom ---
OUT="$(bash "$HTTPS_SH" --dry-run --domain contoh.com --email saya@contoh.com --app-port 3002 --http-port 8080 --https-port 8443)"
expect_contains "dry-run custom: email dipakai" "$OUT" "--email saya@contoh.com"
expect_contains "dry-run custom: listen 8080" "$OUT" "listen 8080;"
expect_contains "dry-run custom: listen 8443 ssl" "$OUT" "listen 8443 ssl http2;"
expect_contains "dry-run custom: redirect menyertakan port" "$OUT" "https://\$host:8443\$request_uri"
expect_contains "dry-run custom: proxy port aplikasi" "$OUT" "proxy_pass http://127.0.0.1:3002;"

# --- dry-run mode satu port ---
OUT="$(bash "$HTTPS_SH" --dry-run --domain contoh.com --single-port 3001 --app-port 3002)"
expect_contains "dry-run satu-port: listen ssl satu port" "$OUT" "listen 3001 ssl http2;"
expect_contains "dry-run satu-port: error_page 497" "$OUT" "error_page 497 =301 https://"
expect_contains "dry-run satu-port: proxy port aplikasi" "$OUT" "proxy_pass http://127.0.0.1:3002;"
expect_contains "dry-run satu-port: ACME challenge" "$OUT" "location /.well-known/acme-challenge/"

# --- validasi yang harus gagal ---
expect_exit_nonzero "tanpa --domain gagal" bash "$HTTPS_SH" --dry-run
expect_exit_nonzero "domain dengan skema gagal" bash "$HTTPS_SH" --dry-run --domain https://contoh.com
expect_exit_nonzero "single-port == app-port gagal" bash "$HTTPS_SH" --dry-run --domain contoh.com --single-port 3001 --app-port 3001
expect_exit_nonzero "http-port == https-port gagal" bash "$HTTPS_SH" --dry-run --domain contoh.com --http-port 8443 --https-port 8443
expect_exit_nonzero "port bukan angka gagal" bash "$HTTPS_SH" --dry-run --domain contoh.com --app-port abc

# --- integrasi install.sh ---
OUT="$(sh "$INSTALL_SH" --help)"
expect_contains "install.sh --help menyebut --https" "$OUT" "--https"
expect_contains "install.sh --help menyebut --single-port" "$OUT" "--single-port"
expect_exit_nonzero "install.sh --https tanpa --domain gagal" sh "$INSTALL_SH" --https
expect_exit_nonzero "install.sh --domain tanpa --https gagal" sh "$INSTALL_SH" --domain contoh.com

if [ "$FAIL" = "1" ]; then
    printf '\nAda tes yang GAGAL.\n'
    exit 1
fi
printf '\nSemua tes dry-run lulus.\n'
