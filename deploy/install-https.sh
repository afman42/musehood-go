#!/bin/bash
# install-https.sh — pasang nginx (reverse proxy) + certbot (Let's Encrypt)
# di depan Musehood Go sampai situs bisa live via HTTPS. OPSIONAL.
#
# Pemakaian:
#   sudo ./deploy/install-https.sh --domain contoh.com
#   sudo ./deploy/install-https.sh --domain contoh.com --email saya@contoh.com
#   sudo ./deploy/install-https.sh --domain contoh.com --single-port 3001 --app-port 3002
#   ./deploy/install-https.sh --domain contoh.com --dry-run
#
# Opsi:
#   --domain DOMAIN     domain publik situs (wajib). DNS domain harus sudah
#                       menunjuk ke server ini (record A) sebelum sertifikat
#                       diterbitkan.
#   --email EMAIL       email untuk akun Let's Encrypt (opsional; tanpa email
#                       dipakai --register-unsafely-without-email)
#   --app-host HOST     host Musehood Go di belakang nginx (bawaan: 127.0.0.1)
#   --app-port PORT     port Musehood Go (bawaan: 3001)
#   --http-port PORT    port HTTP nginx (bawaan: 80)
#   --https-port PORT   port HTTPS nginx (bawaan: 443)
#   --single-port PORT  mode satu port: nginx mendengarkan HTTPS di PORT ini
#                       saja; HTTP polos yang masuk ke port yang sama dialihkan
#                       ke HTTPS (error_page 497). Untuk provider yang
#                       meneruskan port publik 80+443 ke SATU port internal
#                       (mis. sebagian VPS LXC). Aplikasi harus di port lain
#                       (atur --app-port).
#   --staging           pakai server staging Let's Encrypt (untuk tes;
#                       sertifikatnya tidak dipercaya browser)
#   --dry-run           tampilkan rencana (perintah + konfigurasi) tanpa
#                       mengubah apa pun; tidak butuh root
#   -h, --help          bantuan ini
#
# Sifat: idempotent — menjalankan dua kali tidak merusak apa pun (sertifikat
# yang masih berlaku dipakai ulang, konfigurasi nginx ditimpa konsisten).
# Renewal otomatis: timer certbot dari paket Debian/Ubuntu + deploy hook
# yang me-reload nginx sesudah sertifikat diperbarui.
#
# Sesudah selesai, tambahkan domain ke TRUSTED_HOSTS Musehood Go (mis. di
# trusted-hosts.env pada direktori data) lalu restart service-nya.

set -euo pipefail

DOMAIN=""
EMAIL=""
APP_HOST="127.0.0.1"
APP_PORT="3001"
HTTP_PORT="80"
HTTPS_PORT="443"
SINGLE_PORT=""
STAGING=0
DRY_RUN=0

WEBROOT="/var/www/certbot"
SITE_NAME="musehood-https"
SITE_AVAILABLE="/etc/nginx/sites-available/$SITE_NAME"
SITE_ENABLED="/etc/nginx/sites-enabled/$SITE_NAME"
DEFAULT_ENABLED="/etc/nginx/sites-enabled/default"
RENEW_HOOK="/etc/letsencrypt/renewal-hooks/deploy/reload-nginx.sh"

say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

usage() {
    sed -n '2,40p' "$0" | sed 's/^# \{0,1\}//'
}

while [ $# -gt 0 ]; do
    case "$1" in
        --domain) DOMAIN="${2:-}"; shift 2 ;;
        --email) EMAIL="${2:-}"; shift 2 ;;
        --app-host) APP_HOST="${2:-}"; shift 2 ;;
        --app-port) APP_PORT="${2:-}"; shift 2 ;;
        --http-port) HTTP_PORT="${2:-}"; shift 2 ;;
        --https-port) HTTPS_PORT="${2:-}"; shift 2 ;;
        --single-port) SINGLE_PORT="${2:-}"; shift 2 ;;
        --staging) STAGING=1; shift ;;
        --dry-run) DRY_RUN=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) die "opsi tidak dikenal: $1 (lihat --help)" ;;
    esac
done

# ---------- validasi ----------
[ -n "$DOMAIN" ] || die "--domain wajib diisi (mis. --domain contoh.com)"
case "$DOMAIN" in
    *://*|*/*|*:*|*" "*)
        die "--domain harus hostname polos tanpa skema/port/path: $DOMAIN" ;;
esac
case "$DOMAIN" in
    *.*) : ;;
    *) die "--domain harus berupa domain dengan titik (mis. contoh.com): $DOMAIN" ;;
esac
if [ -n "$EMAIL" ]; then
    case "$EMAIL" in
        *@*.*) : ;;
        *) die "--email tidak terlihat seperti alamat email: $EMAIL" ;;
    esac
fi

check_port() {
    case "$2" in
        ''|*[!0-9]*) die "$1 harus angka: $2" ;;
    esac
    if [ "$2" -lt 1 ] || [ "$2" -gt 65535 ]; then
        die "$1 di luar rentang 1-65535: $2"
    fi
}
check_port "--app-port" "$APP_PORT"
check_port "--http-port" "$HTTP_PORT"
check_port "--https-port" "$HTTPS_PORT"
if [ -n "$SINGLE_PORT" ]; then
    check_port "--single-port" "$SINGLE_PORT"
    if [ "$SINGLE_PORT" = "$APP_PORT" ]; then
        die "--single-port ($SINGLE_PORT) sama dengan --app-port — pindahkan Musehood Go ke port lain (mis. --app-port 3002) agar nginx bisa mengambil port $SINGLE_PORT"
    fi
else
    if [ "$HTTP_PORT" = "$APP_PORT" ] || [ "$HTTPS_PORT" = "$APP_PORT" ]; then
        die "port nginx (--http-port/--https-port) tidak boleh sama dengan --app-port ($APP_PORT)"
    fi
    if [ "$HTTP_PORT" = "$HTTPS_PORT" ]; then
        die "--http-port dan --https-port tidak boleh sama (pakai --single-port bila provider meneruskan 80+443 ke satu port)"
    fi
fi

CERT_DIR="/etc/letsencrypt/live/$DOMAIN"
CERT_FILE="$CERT_DIR/fullchain.pem"
KEY_FILE="$CERT_DIR/privkey.pem"

# ---------- potongan konfigurasi nginx ----------
proxy_location() {
    cat <<EOF
    location / {
        proxy_pass http://$APP_HOST:$APP_PORT;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 300s;
    }
EOF
}

acme_location() {
    cat <<EOF
    location /.well-known/acme-challenge/ {
        root $WEBROOT;
    }
EOF
}

# Situs awal (HTTP polos): melayani challenge ACME + proxy, dipakai sebelum
# sertifikat terbit.
initial_site() {
    local listen_port="$HTTP_PORT"
    [ -n "$SINGLE_PORT" ] && listen_port="$SINGLE_PORT"
    cat <<EOF
# Dikelola oleh deploy/install-https.sh (situs awal pra-sertifikat).
server {
    listen $listen_port;
    server_name $DOMAIN;

    client_max_body_size 64m;

$(acme_location)

$(proxy_location)
}
EOF
}

# Situs akhir: HTTPS + redirect HTTP->HTTPS (+ ACME untuk renewal).
final_site() {
    if [ -n "$SINGLE_PORT" ]; then
        cat <<EOF
# Dikelola oleh deploy/install-https.sh — jangan edit manual (akan ditimpa).
# Mode satu port: provider meneruskan port publik 80+443 ke port $SINGLE_PORT.
server {
    listen $SINGLE_PORT ssl http2;
    server_name $DOMAIN;

    ssl_certificate     $CERT_FILE;
    ssl_certificate_key $KEY_FILE;
    ssl_protocols TLSv1.2 TLSv1.3;

    # HTTP polos yang masuk ke port SSL dialihkan ke HTTPS.
    error_page 497 =301 https://\$host\$request_uri;

    client_max_body_size 64m;

$(acme_location)

$(proxy_location)
}
EOF
    else
        local redirect_target="https://\$host\$request_uri"
        if [ "$HTTPS_PORT" != "443" ]; then
            redirect_target="https://\$host:$HTTPS_PORT\$request_uri"
        fi
        cat <<EOF
# Dikelola oleh deploy/install-https.sh — jangan edit manual (akan ditimpa).
server {
    listen $HTTP_PORT;
    server_name $DOMAIN;

$(acme_location)

    location / {
        return 301 $redirect_target;
    }
}

server {
    listen $HTTPS_PORT ssl http2;
    server_name $DOMAIN;

    ssl_certificate     $CERT_FILE;
    ssl_certificate_key $KEY_FILE;
    ssl_protocols TLSv1.2 TLSv1.3;

    client_max_body_size 64m;

$(acme_location)

$(proxy_location)
}
EOF
    fi
}

renew_hook_content() {
    cat <<'EOF'
#!/bin/sh
# Dipasang oleh deploy/install-https.sh: reload nginx sesudah renewal
# sertifikat agar sertifikat baru langsung dipakai.
systemctl reload nginx 2>/dev/null || nginx -s reload 2>/dev/null || true
EOF
}

build_certbot_args() {
    CERTBOT_ARGS=(certbot certonly --webroot -w "$WEBROOT" -d "$DOMAIN" -n --agree-tos)
    if [ -n "$EMAIL" ]; then
        CERTBOT_ARGS+=(--email "$EMAIL")
    else
        CERTBOT_ARGS+=(--register-unsafely-without-email)
    fi
    if [ "$STAGING" = "1" ]; then
        CERTBOT_ARGS+=(--staging)
    fi
}
build_certbot_args

# ---------- dry-run: tampilkan rencana lalu keluar ----------
if [ "$DRY_RUN" = "1" ]; then
    say "== Rencana install-https (dry-run, tidak ada yang diubah) =="
    say "Domain        : $DOMAIN"
    say "Aplikasi      : http://$APP_HOST:$APP_PORT"
    if [ -n "$SINGLE_PORT" ]; then
        say "Mode          : satu port (nginx HTTPS di $SINGLE_PORT, HTTP polos dialihkan via 497)"
    else
        say "Mode          : umum (HTTP $HTTP_PORT -> redirect HTTPS $HTTPS_PORT)"
    fi
    say "Email LE      : ${EMAIL:-(tanpa email)}"
    [ "$STAGING" = "1" ] && say "Server LE     : staging (tes)"
    say ""
    say "Langkah yang akan dijalankan:"
    say "  1. Cek root + OS Debian/Ubuntu (apt)"
    say "  2. apt-get install -y nginx certbot python3-certbot-nginx (yang belum ada)"
    say "  3. mkdir -p $WEBROOT"
    say "  4. Tulis situs awal ke $SITE_AVAILABLE, symlink ke sites-enabled,"
    say "     hapus symlink default bila ada, nginx -t, reload nginx"
    say "  5. ${CERTBOT_ARGS[*]}"
    say "  6. Tulis situs akhir (HTTPS) ke $SITE_AVAILABLE, nginx -t, reload nginx"
    say "  7. Pasang deploy hook renewal: $RENEW_HOOK; aktifkan certbot.timer bila systemd"
    say "  8. Verifikasi: curl HTTPS lokal (200) + HTTP redirect (301)"
    say ""
    say "--- Situs awal ($SITE_AVAILABLE) ---"
    initial_site
    say "--- Situs akhir ($SITE_AVAILABLE) ---"
    final_site
    say "--- Deploy hook renewal ($RENEW_HOOK) ---"
    renew_hook_content
    say ""
    say "Pengingat: tambahkan $DOMAIN ke TRUSTED_HOSTS Musehood Go lalu restart service-nya."
    exit 0
fi

# ---------- cek root + OS ----------
[ "$(id -u)" = "0" ] || die "butuh root — jalankan dengan sudo: sudo $0 --domain $DOMAIN"

OS_ID=""
OS_LIKE=""
if [ -r /etc/os-release ]; then
    # shellcheck disable=SC1091
    . /etc/os-release
    OS_ID="${ID:-}"
    OS_LIKE="${ID_LIKE:-}"
fi
case " $OS_ID $OS_LIKE " in
    *" debian "*|*" ubuntu "*) : ;;
    *)
        die "OS tidak didukung (terdeteksi: ${OS_ID:-tidak diketahui}) — script ini hanya untuk Debian/Ubuntu (apt). Pasang nginx + certbot manual untuk distro lain, lihat docs/deployment.md"
        ;;
esac
command -v apt-get >/dev/null 2>&1 || die "apt-get tidak ditemukan — script ini hanya untuk Debian/Ubuntu"

# ---------- pasang paket ----------
missing_pkgs=()
for pkg in nginx certbot python3-certbot-nginx; do
    if ! dpkg -s "$pkg" >/dev/null 2>&1; then
        missing_pkgs+=("$pkg")
    fi
done
if [ "${#missing_pkgs[@]}" -gt 0 ]; then
    say "Memasang paket: ${missing_pkgs[*]} ..."
    export DEBIAN_FRONTEND=noninteractive
    apt-get update
    apt-get install -y "${missing_pkgs[@]}"
else
    say "Paket nginx + certbot sudah terpasang."
fi

mkdir -p "$WEBROOT/.well-known/acme-challenge"
# nginx (www-data) harus bisa membaca file challenge ACME di webroot.
chmod 755 "$WEBROOT" "$WEBROOT/.well-known" "$WEBROOT/.well-known/acme-challenge"

reload_nginx() {
    nginx -t
    if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
        systemctl enable nginx >/dev/null 2>&1 || true
        systemctl reload nginx 2>/dev/null || systemctl restart nginx
    else
        nginx -s reload 2>/dev/null || nginx
    fi
}

write_site() {
    # $1 = fungsi penghasil konfigurasi
    "$1" > "$SITE_AVAILABLE"
    ln -sf "$SITE_AVAILABLE" "$SITE_ENABLED"
    if [ -e "$DEFAULT_ENABLED" ] || [ -L "$DEFAULT_ENABLED" ]; then
        rm -f "$DEFAULT_ENABLED"
        say "Symlink situs default nginx dihapus (digantikan situs $SITE_NAME)."
    fi
    reload_nginx
}

# ---------- situs awal + sertifikat ----------
say "Menulis situs awal (HTTP) untuk $DOMAIN ..."
write_site initial_site

if [ -f "$CERT_FILE" ] && [ -f "$KEY_FILE" ]; then
    say "Sertifikat untuk $DOMAIN sudah ada — dipakai ulang (certbot akan memperbaruinya bila mendekati kedaluwarsa)."
fi
say "Meminta sertifikat Let's Encrypt untuk $DOMAIN ..."
if ! "${CERTBOT_ARGS[@]}"; then
    die "certbot gagal menerbitkan sertifikat untuk $DOMAIN. Periksa: (1) DNS $DOMAIN menunjuk ke server ini (record A), (2) port publik 80 bisa mencapai nginx di server ini (firewall/provider), (3) tidak ada layanan lain yang merebut port tersebut. Situs HTTP awal tetap terpasang; jalankan ulang script ini sesudah DNS benar."
fi
if [ ! -f "$CERT_FILE" ] || [ ! -f "$KEY_FILE" ]; then
    die "sertifikat tidak ditemukan di $CERT_DIR sesudah certbot — periksa output certbot di atas"
fi

# ---------- situs akhir HTTPS ----------
say "Menulis situs akhir (HTTPS) ..."
write_site final_site

# ---------- renewal otomatis ----------
mkdir -p "$(dirname "$RENEW_HOOK")"
renew_hook_content > "$RENEW_HOOK"
chmod +x "$RENEW_HOOK"
say "Deploy hook renewal dipasang: $RENEW_HOOK"
if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
    if systemctl enable --now certbot.timer >/dev/null 2>&1; then
        say "certbot.timer aktif (renewal otomatis)."
    else
        say "Peringatan: certbot.timer tidak bisa diaktifkan — periksa 'systemctl status certbot.timer'."
    fi
fi

# ---------- verifikasi ----------
say "Verifikasi lokal ..."
verify_ok=1
http_status() {
    # Argumen diteruskan ke curl; cetak kode status HTTP atau 000.
    local code
    code="$(curl -s --noproxy '*' -o /dev/null -w '%{http_code}' --max-time 15 "$@" 2>/dev/null || true)"
    printf '%s' "${code:-000}"
}
if [ -n "$SINGLE_PORT" ]; then
    https_code="$(http_status -k --resolve "$DOMAIN:$SINGLE_PORT:127.0.0.1" "https://$DOMAIN:$SINGLE_PORT/")"
    http_code="$(http_status -H "Host: $DOMAIN" "http://127.0.0.1:$SINGLE_PORT/")"
else
    https_code="$(http_status -k --resolve "$DOMAIN:$HTTPS_PORT:127.0.0.1" "https://$DOMAIN:$HTTPS_PORT/")"
    http_code="$(http_status -H "Host: $DOMAIN" "http://127.0.0.1:$HTTP_PORT/")"
fi
say "  HTTPS lokal: $https_code (diharapkan 200)"
say "  HTTP lokal : $http_code (diharapkan 301)"
if [ "$https_code" != "200" ]; then
    verify_ok=0
    say "  Peringatan: HTTPS belum 200 — nginx+sertifikat terpasang, tapi aplikasi di http://$APP_HOST:$APP_PORT belum menjawab 200. Pastikan Musehood Go berjalan dan $DOMAIN ada di TRUSTED_HOSTS-nya."
fi
if [ "$http_code" != "301" ]; then
    verify_ok=0
    say "  Peringatan: HTTP belum mengembalikan 301 — periksa log nginx: /var/log/nginx/error.log"
fi

# ---------- ringkasan ----------
say ""
say "== Selesai =="
if [ -n "$SINGLE_PORT" ]; then
    say "Situs live: https://$DOMAIN (nginx port $SINGLE_PORT -> aplikasi $APP_HOST:$APP_PORT)"
else
    say "Situs live: https://$DOMAIN (nginx $HTTPS_PORT -> aplikasi $APP_HOST:$APP_PORT; HTTP $HTTP_PORT dialihkan ke HTTPS)"
fi
say "Sertifikat: $CERT_FILE (renewal otomatis via certbot.timer + deploy hook reload nginx)"
say ""
say "Langkah terakhir (wajib): tambahkan $DOMAIN ke TRUSTED_HOSTS Musehood Go"
say "— mis. isi baris TRUSTED_HOSTS=$DOMAIN di trusted-hosts.env pada direktori"
say "data — lalu restart service Musehood Go. Tanpa itu aplikasi menolak 403."
[ "$verify_ok" = "1" ] || say "(Verifikasi lokal belum hijau semua — lihat peringatan di atas.)"
