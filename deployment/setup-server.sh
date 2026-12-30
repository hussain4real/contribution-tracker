#!/usr/bin/env bash
# Run from a root-owned checkout or deployment bundle on a fresh Ubuntu 24.04 VPS.
set -euo pipefail
umask 022

die() { echo "$*" >&2; exit 1; }
[[ $EUID == 0 && ( $# == 1 || $# == 2 ) ]] || die "Usage: sudo $0 /path/to/github.pub [staging|production]"
target=${2:-staging}
case "$target" in
    staging) site=staging.familyfunds.app; high=896M; max=1152M; cpu=100% ;;
    production) site=familyfunds.app; high=1344M; max=1792M; cpu=175% ;;
    *) die "Unknown target" ;;
esac
grep -qx 'VERSION_ID="24.04"' /etc/os-release || die "Expected Ubuntu 24.04 LTS"
dir=$(cd "$(dirname "$0")" && pwd)
user=familyfund-$target
role=familyfund_$target
base=/srv/$user
config=/etc/$user
tls=/etc/nginx/tls
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

ssh-keygen -lf "$1" >/dev/null
read -r keytype keydata _ < "$1"
[[ $keytype == ssh-ed25519 ]] || die "Use a dedicated Ed25519 public key"
[[ -s $tls/$site.pem && -s $tls/$site.key ]] || die "Install the $target Origin CA certificate and key first."

export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y ca-certificates curl openssl nginx postgresql postgresql-client \
    sudo snapd dbus-user-session fonts-liberation fonts-noto-core python3.12 python3.12-venv \
    tesseract-ocr tesseract-ocr-eng
systemctl enable --now postgresql nginx snapd.socket
snap wait system seed.loaded
snap list chromium >/dev/null 2>&1 || snap install chromium

# The Go executable and public assets are built in CI. Offline ML and speech use Python.
python3.12 -m venv "/opt/${user}-uv"
"/opt/${user}-uv/bin/pip" install --only-binary=:all: --require-hashes -r /dev/stdin <<'REQUIREMENTS'
uv==0.11.21 \
    --hash=sha256:b9ecdefa81db7e966d1655988cad6f840316228381dd69131ebc4ae9362bbccd \
    --hash=sha256:4ed98ff3165bf7b339692d0df918b87e6d36eb0bed5183466330d27d5730d57b
REQUIREMENTS

if ! id "$user" >/dev/null 2>&1; then
    useradd --create-home --user-group --shell /bin/bash "$user"
fi
[[ $(id -gn "$user") == "$user" ]] || die "Unexpected $target user group"
uid=$(id -u "$user")
[[ $uid -ge 1000 ]] || die "Expected a dedicated login user for Chromium"
install -d -m 0700 -o "$user" -g "$user" "$base" "$base/releases" \
    "$base/storage" "$base/storage"/{app,app/private,app/public,framework,framework/cache,logs} "/home/$user/.ssh"
install -d -m 0750 -o root -g "$user" "$config"

if [[ ! -e $config/.env ]]; then
    db_password=$(openssl rand -hex 32)
    while IFS= read -r line; do
        case "$line" in
            APP_KEY=) echo "APP_KEY=base64:$(openssl rand -base64 32)" ;;
            BACKUP_ARCHIVE_PASSWORD=) echo "BACKUP_ARCHIVE_PASSWORD=$(openssl rand -hex 32)" ;;
            DATABASE_URL=*) echo "${line/REPLACE_DB_PASSWORD/$db_password}" ;;
            *) printf '%s\n' "$line" ;;
        esac
    done < "$dir/.env.$target.example" > "$tmp/env"
    install -o root -g "$user" -m 0640 "$tmp/env" "$config/.env"
fi

# Only create missing objects. Never rotate an existing role or adopt another database.
DB_PASSWORD=$(sed -nE "s|^DATABASE_URL=postgres://$role:([0-9a-f]{64})@127\.0\.0\.1:5432/$role\?sslmode=disable$|\1|p" "$config/.env")
[[ $DB_PASSWORD =~ ^[0-9a-f]{64}$ ]] || die "Expected the generated $target DATABASE_URL"
export DB_PASSWORD
runuser -u postgres -- psql -X -v ON_ERROR_STOP=1 -v role="$role" -d postgres <<'SQL'
\getenv password DB_PASSWORD
SELECT format('CREATE ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS CONNECTION LIMIT 30 PASSWORD %L', :'role', :'password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = :'role') \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'role', :'role')
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'role') \gexec
SELECT EXISTS (SELECT FROM pg_database d JOIN pg_roles r ON d.datdba = r.oid
               WHERE d.datname = :'role' AND r.rolname = :'role' AND r.rolcanlogin
                 AND NOT (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls)
                 AND NOT EXISTS (SELECT FROM pg_auth_members WHERE member = r.oid)) AS isolated \gset
\if :isolated
REVOKE ALL ON DATABASE :"role" FROM PUBLIC;
\else
DO $$ BEGIN RAISE EXCEPTION 'Unexpected database owner or role privileges'; END $$;
\endif
SQL
PGPASSWORD="$DB_PASSWORD" psql -X -w -h 127.0.0.1 -U "$role" -d "$role" -c 'SELECT 1' >/dev/null
unset DB_PASSWORD db_password

install -o root -g root -m 0755 "$dir/deploy.sh" "/usr/local/bin/$user-deploy"
printf 'restrict,command="/usr/local/bin/%s-deploy" %s %s\n' "$user" "$keytype" "$keydata" > "$tmp/authorized_keys"
install -m 0600 -o "$user" -g "$user" "$tmp/authorized_keys" "/home/$user/.ssh/authorized_keys"

# Snap runs Chromium in a user scope. Keep it and the services under one memory cap.
loginctl enable-linger "$user"
systemctl start "user@$uid.service"
systemctl set-property "user-$uid.slice" "CPUQuota=$cpu" "MemoryHigh=$high" "MemoryMax=$max"
install -o root -g root -m 0644 "$dir/systemd/$user"-* /etc/systemd/system/
install -d "/etc/systemd/system/$user-.service.d"
cat > "/etc/systemd/system/$user-.service.d/runtime.conf" <<EOF
[Unit]
After=user@$uid.service
Wants=user@$uid.service

[Service]
Slice=user-$uid.slice
Environment=XDG_RUNTIME_DIR=/run/user/$uid DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$uid/bus
EOF
bash "$dir/setup-voice.sh" "$target"
for action in restart stop; do
    echo "$user ALL=(root) NOPASSWD: /usr/bin/systemctl $action $user-web.service $user-queue.service $user-schedule.timer"
    if [[ $target == production ]]; then
        echo "$user ALL=(root) NOPASSWD: /usr/bin/systemctl $action $user-web.service"
    fi
done > "$tmp/sudoers"
visudo -cf "$tmp/sudoers"
install -o root -g root -m 0440 "$tmp/sudoers" "/etc/sudoers.d/$user"
if [[ $target == production ]]; then
    apt-get install -y --no-install-recommends rclone
    if ! id familyfund-archive >/dev/null 2>&1; then
        useradd --system --user-group --home-dir /var/lib/familyfund-production-archive \
            --shell /usr/sbin/nologin familyfund-archive
    fi
    install -d -m 0700 -o familyfund-archive -g familyfund-archive /var/lib/familyfund-production-archive
    install -o root -g root -m 0755 "$dir/offsite-production.sh" /usr/local/bin/familyfund-production-offsite
fi
systemctl daemon-reload
systemctl enable "$user-web.service" "$user-queue.service" "$user-schedule.timer"
if [[ $target == production ]]; then
    systemctl enable familyfund-production-offsite.timer
fi

chmod 0600 "$tls/$site.key"
if [[ ! -s $tls/cloudflare-origin-rsa.pem ]]; then
    curl -fsS --retry 3 https://developers.cloudflare.com/ssl/static/origin_ca_rsa_root.pem -o "$tmp/ca"
    install -m 0644 "$tmp/ca" "$tls/cloudflare-origin-rsa.pem"
fi
openssl verify -verify_hostname "$site" -CAfile "$tls/cloudflare-origin-rsa.pem" "$tls/$site.pem"

for family in 4 6; do
    curl -fsS --retry 3 "https://www.cloudflare.com/ips-v$family" -o "$tmp/ips-v$family"
done
python3 - "$tmp" > "$tmp/cloudflare.conf" <<'PY'
import ipaddress
import pathlib
import sys

for version in (4, 6):
    lines = (pathlib.Path(sys.argv[1]) / f"ips-v{version}").read_text().splitlines()
    if not lines:
        raise SystemExit("Empty Cloudflare IP list")
    for line in lines:
        network = ipaddress.ip_network(line)
        if network.version != version or not network.is_global or not network.prefixlen:
            raise SystemExit("Unexpected Cloudflare IP range")
        print(f"set_real_ip_from {network};")
PY
install -m 0644 "$tmp/cloudflare.conf" "/etc/nginx/snippets/$user-cloudflare.conf"
install -m 0644 "$dir/nginx/legacy-family-links.conf" "/etc/nginx/snippets/$user-family-links.conf"
install -m 0644 "$dir/nginx/$site.conf" "/etc/nginx/sites-available/$site.conf"
ln -sfn "/etc/nginx/sites-available/$site.conf" "/etc/nginx/sites-enabled/$site.conf"
nginx -t
systemctl reload nginx
echo "$target installed. Configure $config/.env before the first release."
