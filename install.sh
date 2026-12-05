#!/bin/sh
# install.sh — pemasang Musehood Go untuk Linux (opsional service latar).
#
# Pemakaian:
#   ./install.sh                      # pasang binary saja
#   sudo ./install.sh --service       # binary + service (systemd/OpenRC/SysV)
#   sudo ./install.sh --service --https --domain contoh.com
#                                     # + nginx + certbot HTTPS (opsional)
#   sudo ./install.sh --uninstall     # lepas service + binary (data dipertahankan)
#
# Opsi:
#   --version vX.Y.Z    versi rilis GitHub (bawaan: terbaru)
#   --prefix DIR        direktori binary (bawaan: /usr/local/bin sebagai root,
#                       ~/.local/bin bila bukan root)
#   --service           pasang juga service latar (butuh root)
#   --service-name NAMA nama service (bawaan: musehood-go)
#   --user NAMA         user sistem untuk service (bawaan: musehood)
#   --host HOST         host dengar (bawaan: 127.0.0.1)
#   --port PORT         port dengar (bawaan: 3001)
#   --data-dir DIR      direktori data (bawaan: /var/lib/musehood-go)
#   --binary PATH       pakai binary lokal ini, jangan unduh
#   --uninstall         lepas service + binary
#   --https             pasang juga nginx + certbot HTTPS (butuh --domain; root)
#   --domain DOMAIN     domain publik untuk --https
#   --email EMAIL       email Let's Encrypt untuk --https (opsional)
#   --http-port PORT    port HTTP nginx untuk --https (bawaan: 80)
#   --https-port PORT   port HTTPS nginx untuk --https (bawaan: 443)
#   --single-port PORT  mode satu port untuk --https (provider meneruskan
#                       80+443 ke satu port internal; aplikasi pindah port)
#   -h, --help          bantuan ini
#
# Repo GitHub bersifat privat: set GITHUB_TOKEN bila unduhan butuh autentikasi.

set -eu

REPO="afman42/musehood-go"
VERSION=""
PREFIX=""
SERVICE=0
SERVICE_NAME="musehood-go"
SVC_USER="musehood"
HOST="127.0.0.1"
PORT="3001"
DATA_DIR="/var/lib/musehood-go"
LOCAL_BINARY=""
UNINSTALL=0
HTTPS=0
HTTPS_DOMAIN=""
HTTPS_EMAIL=""
HTTPS_HTTP_PORT="80"
HTTPS_HTTPS_PORT="443"
HTTPS_SINGLE_PORT=""

say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
    case "$1" in
        --version) VERSION="$2"; shift 2 ;;
        --prefix) PREFIX="$2"; shift 2 ;;
        --service) SERVICE=1; shift ;;
        --service-name) SERVICE_NAME="$2"; shift 2 ;;
        --user) SVC_USER="$2"; shift 2 ;;
        --host) HOST="$2"; shift 2 ;;
        --port) PORT="$2"; shift 2 ;;
        --data-dir) DATA_DIR="$2"; shift 2 ;;
        --binary) LOCAL_BINARY="$2"; shift 2 ;;
        --uninstall) UNINSTALL=1; shift ;;
        --https) HTTPS=1; shift ;;
        --domain) HTTPS_DOMAIN="$2"; shift 2 ;;
        --email) HTTPS_EMAIL="$2"; shift 2 ;;
        --http-port) HTTPS_HTTP_PORT="$2"; shift 2 ;;
        --https-port) HTTPS_HTTPS_PORT="$2"; shift 2 ;;
        --single-port) HTTPS_SINGLE_PORT="$2"; shift 2 ;;
        -h|--help) sed -n '2,32p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
        *) die "opsi tidak dikenal: $1 (lihat --help)" ;;
    esac
done

case "$PORT" in
    ''|*[!0-9]*) die "--port harus angka" ;;
esac

# ---------- validasi opsi --https ----------
if [ "$HTTPS" = "1" ]; then
    [ -n "$HTTPS_DOMAIN" ] || die "--https butuh --domain (mis. --https --domain contoh.com)"
    [ "$UNINSTALL" = "0" ] || die "--https tidak bisa digabung dengan --uninstall"
    for _p in "$HTTPS_HTTP_PORT" "$HTTPS_HTTPS_PORT" "$HTTPS_SINGLE_PORT"; do
        case "$_p" in
            ''|*[!0-9]*) [ -z "$_p" ] || die "port untuk --https harus angka: $_p" ;;
        esac
    done
elif [ -n "$HTTPS_DOMAIN" ] || [ -n "$HTTPS_EMAIL" ] || [ -n "$HTTPS_SINGLE_PORT" ]; then
    die "--domain/--email/--single-port hanya berlaku dengan --https"
fi

IS_ROOT=0
[ "$(id -u)" = "0" ] && IS_ROOT=1

if [ -z "$PREFIX" ]; then
    if [ "$IS_ROOT" = "1" ]; then PREFIX="/usr/local/bin"; else PREFIX="$HOME/.local/bin"; fi
fi
BIN_PATH="$PREFIX/musehood-go"

# ---------- deteksi init system ----------
detect_init() {
    if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
        echo systemd
    elif command -v rc-service >/dev/null 2>&1 || [ -x /sbin/openrc-run ]; then
        echo openrc
    elif [ -d /etc/init.d ]; then
        echo sysv
    else
        echo none
    fi
}

# ---------- pasang HTTPS opsional (nginx + certbot) ----------
run_https() {
    _script_dir="$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)"
    _https_script="$_script_dir/deploy/install-https.sh"
    [ -f "$_https_script" ] || die "script HTTPS tidak ditemukan: $_https_script"
    _app_host="$HOST"
    case "$_app_host" in
        0.0.0.0|"") _app_host="127.0.0.1" ;;
    esac
    set -- --domain "$HTTPS_DOMAIN" --app-host "$_app_host" --app-port "$PORT"
    [ -n "$HTTPS_EMAIL" ] && set -- "$@" --email "$HTTPS_EMAIL"
    if [ -n "$HTTPS_SINGLE_PORT" ]; then
        set -- "$@" --single-port "$HTTPS_SINGLE_PORT"
    else
        set -- "$@" --http-port "$HTTPS_HTTP_PORT" --https-port "$HTTPS_HTTPS_PORT"
    fi
    say ""
    say "Memasang HTTPS (nginx + certbot) untuk $HTTPS_DOMAIN ..."
    if [ -x "$_https_script" ]; then
        "$_https_script" "$@"
    else
        bash "$_https_script" "$@"
    fi
}

# ---------- uninstall ----------
if [ "$UNINSTALL" = "1" ]; then
    [ "$IS_ROOT" = "1" ] || die "--uninstall butuh root (jalankan dengan sudo)"
    INIT="$(detect_init)"
    case "$INIT" in
        systemd)
            systemctl disable --now "$SERVICE_NAME" 2>/dev/null || true
            rm -f "/etc/systemd/system/$SERVICE_NAME.service"
            systemctl daemon-reload
            ;;
        openrc)
            rc-service "$SERVICE_NAME" stop 2>/dev/null || true
            rc-update del "$SERVICE_NAME" default 2>/dev/null || true
            rm -f "/etc/init.d/$SERVICE_NAME"
            ;;
        sysv)
            "/etc/init.d/$SERVICE_NAME" stop 2>/dev/null || true
            update-rc.d -f "$SERVICE_NAME" remove 2>/dev/null || chkconfig --del "$SERVICE_NAME" 2>/dev/null || true
            rm -f "/etc/init.d/$SERVICE_NAME"
            ;;
    esac
    rm -f "$BIN_PATH"
    say "Service dan binary dilepas. Data di $DATA_DIR dipertahankan."
    exit 0
fi

# ---------- unduh / salin binary ----------
if [ -n "$LOCAL_BINARY" ]; then
    [ -f "$LOCAL_BINARY" ] || die "binary lokal tidak ditemukan: $LOCAL_BINARY"
    mkdir -p "$PREFIX"
    cp "$LOCAL_BINARY" "$BIN_PATH"
else
    ARCH="$(uname -m)"
    case "$ARCH" in
        x86_64|amd64) ARCH="amd64" ;;
        aarch64|arm64) ARCH="arm64" ;;
        i386|i686) ARCH="386" ;;
        armv7l|armv6l|armhf) ARCH="arm" ;;
        riscv64) ARCH="riscv64" ;;
        ppc64le) ARCH="ppc64le" ;;
        ppc64) ARCH="ppc64" ;;
        s390x) ARCH="s390x" ;;
        mips64el) ARCH="mips64le" ;;
        mips64) ARCH="mips64" ;;
        mipsel) ARCH="mipsle" ;;
        mips) ARCH="mips" ;;
        loongarch64) ARCH="loong64" ;;
        *) die "arsitektur tidak dikenal: $ARCH" ;;
    esac
    ASSET="musehood-go-linux-$ARCH"
    if [ -n "$VERSION" ]; then
        URL="https://github.com/$REPO/releases/download/$VERSION/$ASSET"
    else
        URL="https://github.com/$REPO/releases/latest/download/$ASSET"
    fi
    say "Mengunduh $ASSET ..."
    mkdir -p "$PREFIX"
    TMP="$(mktemp)"
    trap 'rm -f "$TMP" "$TMP.sums"' EXIT
    if command -v curl >/dev/null 2>&1; then
        if [ -n "${GITHUB_TOKEN:-}" ]; then
            curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" -o "$TMP" "$URL" || die "unduhan gagal: $URL"
        else
            curl -fsSL -o "$TMP" "$URL" || die "unduhan gagal: $URL (repo privat? set GITHUB_TOKEN)"
        fi
    elif command -v wget >/dev/null 2>&1; then
        if [ -n "${GITHUB_TOKEN:-}" ]; then
            wget -q --header="Authorization: Bearer $GITHUB_TOKEN" -O "$TMP" "$URL" || die "unduhan gagal: $URL"
        else
            wget -q -O "$TMP" "$URL" || die "unduhan gagal: $URL (repo privat? set GITHUB_TOKEN)"
        fi
    else
        die "butuh curl atau wget untuk mengunduh"
    fi
    # Verifikasi SHA256 terhadap SHA256SUMS.txt rilis yang sama bila
    # tersedia dan sha256sum ada; ketidakcocokan = gagal pasang.
    SUMS_URL="${URL%/*}/SHA256SUMS.txt"
    if command -v sha256sum >/dev/null 2>&1; then
        if command -v curl >/dev/null 2>&1; then
            if [ -n "${GITHUB_TOKEN:-}" ]; then
                curl -fsSL -H "Authorization: Bearer $GITHUB_TOKEN" -o "$TMP.sums" "$SUMS_URL" 2>/dev/null || true
            else
                curl -fsSL -o "$TMP.sums" "$SUMS_URL" 2>/dev/null || true
            fi
        elif command -v wget >/dev/null 2>&1; then
            if [ -n "${GITHUB_TOKEN:-}" ]; then
                wget -q --header="Authorization: Bearer $GITHUB_TOKEN" -O "$TMP.sums" "$SUMS_URL" 2>/dev/null || true
            else
                wget -q -O "$TMP.sums" "$SUMS_URL" 2>/dev/null || true
            fi
        fi
        if [ -s "$TMP.sums" ]; then
            EXPECTED="$(awk -v a="$ASSET" '$2 == a {print $1}' "$TMP.sums")"
            if [ -n "$EXPECTED" ]; then
                ACTUAL="$(sha256sum "$TMP" | awk '{print $1}')"
                [ "$ACTUAL" = "$EXPECTED" ] || die "SHA256 tidak cocok untuk $ASSET (unduhan rusak/diubah?)"
                say "SHA256 terverifikasi: $ASSET"
            else
                say "Peringatan: $ASSET tidak ada di SHA256SUMS.txt; verifikasi dilewati."
            fi
        else
            say "Peringatan: SHA256SUMS.txt tidak bisa diunduh; verifikasi dilewati."
        fi
        rm -f "$TMP.sums"
    fi
    mv "$TMP" "$BIN_PATH"
    trap - EXIT
fi
chmod 755 "$BIN_PATH"
say "Binary terpasang: $BIN_PATH ($("$BIN_PATH" -version 2>/dev/null || echo 'versi tidak diketahui'))"

# ---------- template trusted-hosts.env ----------
# Unit service membaca $DATA_DIR/trusted-hosts.env (EnvironmentFile). Buat
# template berkomentar bila belum ada; JANGAN pernah menimpa file lama.
mkdir -p "$DATA_DIR"
TRUSTED_ENV="$DATA_DIR/trusted-hosts.env"
if [ ! -f "$TRUSTED_ENV" ]; then
    cat > "$TRUSTED_ENV" <<'EOF'
# Host tambahan yang dipercaya (hostname, IP, *.domain, atau * untuk semua host; port diabaikan).
# Pisahkan dengan koma, mis.: TRUSTED_HOSTS=contoh.com,*.contoh.com,203.0.113.7
TRUSTED_HOSTS=
EOF
    say "Template dibuat: $TRUSTED_ENV — isi TRUSTED_HOSTS (mis. domainmu), lalu restart service sesudah edit."
fi

if [ "$SERVICE" = "0" ]; then
    if [ "$HTTPS" = "1" ]; then
        run_https
        say ""
        say "Tambahkan $HTTPS_DOMAIN ke TRUSTED_HOSTS di $TRUSTED_ENV (atau flag -trusted-hosts) sebelum menjalankan aplikasi."
    fi
    say ""
    say "Jalankan manual: $BIN_PATH -host $HOST -port $PORT -data-dir $DATA_DIR"
    say "Untuk service latar: sudo $0 --service"
    exit 0
fi

# ---------- pasang service ----------
[ "$IS_ROOT" = "1" ] || die "--service butuh root (jalankan dengan sudo)"

if ! id "$SVC_USER" >/dev/null 2>&1; then
    if command -v useradd >/dev/null 2>&1; then
        useradd --system --no-create-home --shell /usr/sbin/nologin "$SVC_USER" 2>/dev/null \
            || useradd --system --no-create-home --shell /sbin/nologin "$SVC_USER"
    elif command -v adduser >/dev/null 2>&1; then
        adduser -S -D -H -s /sbin/nologin "$SVC_USER"
    else
        die "tidak bisa membuat user $SVC_USER (useradd/adduser tidak ada)"
    fi
    say "User sistem dibuat: $SVC_USER"
fi
mkdir -p "$DATA_DIR"
chown "$SVC_USER" "$DATA_DIR" 2>/dev/null || chown "$SVC_USER:$SVC_USER" "$DATA_DIR" 2>/dev/null \
    || say "Peringatan: chown $DATA_DIR ke $SVC_USER gagal — pastikan user itu bisa menulis ke direktori tersebut."
chown "$SVC_USER" "$TRUSTED_ENV" 2>/dev/null || chown "$SVC_USER:$SVC_USER" "$TRUSTED_ENV" 2>/dev/null \
    || say "Peringatan: chown $TRUSTED_ENV ke $SVC_USER gagal — pastikan user itu bisa membaca file tersebut."

SCRIPT_DIR="$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)"
render() {
    sed -e "s|@BIN@|$BIN_PATH|g" -e "s|@USER@|$SVC_USER|g" \
        -e "s|@DATA_DIR@|$DATA_DIR|g" -e "s|@HOST@|$HOST|g" -e "s|@PORT@|$PORT|g" "$1"
}

INIT="$(detect_init)"
case "$INIT" in
    systemd)
        TEMPLATE="$SCRIPT_DIR/packaging/systemd/musehood-go.service"
        [ -f "$TEMPLATE" ] || die "template tidak ditemukan: $TEMPLATE"
        render "$TEMPLATE" > "/etc/systemd/system/$SERVICE_NAME.service"
        systemctl daemon-reload
        systemctl enable --now "$SERVICE_NAME"
        ;;
    openrc)
        TEMPLATE="$SCRIPT_DIR/packaging/openrc/musehood-go"
        [ -f "$TEMPLATE" ] || die "template tidak ditemukan: $TEMPLATE"
        render "$TEMPLATE" > "/etc/init.d/$SERVICE_NAME"
        chmod +x "/etc/init.d/$SERVICE_NAME"
        rc-update add "$SERVICE_NAME" default
        rc-service "$SERVICE_NAME" start
        ;;
    sysv)
        TEMPLATE="$SCRIPT_DIR/packaging/sysv/musehood-go"
        [ -f "$TEMPLATE" ] || die "template tidak ditemukan: $TEMPLATE"
        render "$TEMPLATE" > "/etc/init.d/$SERVICE_NAME"
        chmod +x "/etc/init.d/$SERVICE_NAME"
        update-rc.d "$SERVICE_NAME" defaults 2>/dev/null || chkconfig --add "$SERVICE_NAME" 2>/dev/null || true
        "/etc/init.d/$SERVICE_NAME" start
        ;;
    *)
        die "init system tidak dikenal — jalankan manual: $BIN_PATH -host $HOST -port $PORT -data-dir $DATA_DIR"
        ;;
esac

# ---------- verifikasi ----------
sleep 2
CHECK_HOST="$HOST"
[ -z "$CHECK_HOST" ] && CHECK_HOST="127.0.0.1"
OK=0
i=0
while [ "$i" -lt 10 ]; do
    if command -v curl >/dev/null 2>&1; then
        curl -fsS "http://$CHECK_HOST:$PORT/healthz" >/dev/null 2>&1 && OK=1 && break
    elif command -v wget >/dev/null 2>&1; then
        wget -q -O /dev/null "http://$CHECK_HOST:$PORT/healthz" && OK=1 && break
    else
        OK=1; break
    fi
    i=$((i + 1)); sleep 1
done
if [ "$OK" = "1" ]; then
    say "Service $SERVICE_NAME berjalan: http://$CHECK_HOST:$PORT"
else
    say "Service terpasang tapi belum menjawab di http://$CHECK_HOST:$PORT — periksa log service."
    exit 1
fi

if [ "$HTTPS" = "1" ]; then
    run_https
    say ""
    say "Tambahkan $HTTPS_DOMAIN ke TRUSTED_HOSTS di $TRUSTED_ENV lalu restart service $SERVICE_NAME."
fi
