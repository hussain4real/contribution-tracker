#!/usr/bin/env bash
# Exercise the real production server block on loopback with disposable TLS.
set -euo pipefail
umask 077
work=$(mktemp -d)
trap 'if [[ -s $work/nginx.pid ]]; then kill -QUIT "$(cat "$work/nginx.pid")"; fi; rm -rf "$work"' EXIT

openssl req -newkey rsa:2048 -nodes -x509 -days 1 -subj '/CN=familyfunds.app' \
    -addext 'subjectAltName=DNS:familyfunds.app' \
    -keyout "$work/familyfunds.app.key" -out "$work/familyfunds.app.pem" 2>/dev/null
printf 'set_real_ip_from 127.0.0.1;\n' > "$work/cloudflare.conf"
cp deployment/nginx/legacy-family-links.conf "$work/family-links.conf"
sed -e 's/listen 80;/listen 127.0.0.1:18080;/' \
    -e 's/listen 443 /listen 127.0.0.1:18443 /' -e '/listen \[::\]/d' \
    -e "s|/etc/nginx/tls/|$work/|g" -e "s|/var/log/nginx/|$work/|g" \
    -e "s|/etc/nginx/snippets/familyfund-production-cloudflare.conf|$work/cloudflare.conf|" \
    -e "s|/etc/nginx/snippets/familyfund-production-family-links.conf|$work/family-links.conf|" \
    -e "s|/etc/familyfund-production.live|$work/live|" \
    deployment/nginx/familyfunds.app.conf > "$work/site.conf"
cat > "$work/nginx.conf" <<EOF
pid $work/nginx.pid;
error_log $work/error.log;
events {}
http {
    access_log off;
    client_body_temp_path $work/client;
    proxy_temp_path $work/proxy;
    fastcgi_temp_path $work/fastcgi;
    uwsgi_temp_path $work/uwsgi;
    scgi_temp_path $work/scgi;
    include $work/site.conf;
}
EOF
nginx -t -p "$work" -c "$work/nginx.conf"
nginx -p "$work" -c "$work/nginx.conf"
request() {
    curl --silent --show-error --max-time 10 --noproxy '*' --request "${2:-GET}" \
        --connect-to familyfunds.app:443:127.0.0.1:18443 --cacert "$work/familyfunds.app.pem" \
        -H 'CF-Connecting-IP: 203.0.113.19' -D "$work/headers" -o /dev/null \
        -w '%{http_code}' "https://familyfunds.app/$1"
}
[[ $(request up) == 200 ]]
grep -iq '^x-familyfund-origin: go' "$work/headers"
[[ $(request login) == 200 ]]
grep -Eiq '^set-cookie: familyfund_production_session=.*; secure' "$work/headers"
for path in 'demo-family/dashboard' 'demo-family/contributions/43' 'demo-family/pay/callback?reference=demo%2B1&trxref=abc'; do
    [[ $(request "$path") == 302 ]]
    grep -Fiq "location: https://familyfunds.app/f/$path" "$work/headers"
done
[[ $(request demo-family/payments POST) == 404 ]]
[[ $(request f/demo-family/dashboard) == 302 ]]
grep -Eiq '^location: (https://familyfunds.app)?/login' "$work/headers"
[[ $(request oauth/authorize) == 410 ]]
[[ $(request mcp/family-fund) == 410 ]]
