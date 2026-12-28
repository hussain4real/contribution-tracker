#!/usr/bin/env bash
# The forced SSH command derives its target from the isolated login account.
set -euo pipefail
umask 077

die() { echo "$*" >&2; exit 1; }
user=$(id -un)
case "$user" in
    familyfund-staging) target=staging; site=staging.familyfunds.app; port=8001; backup=s3 ;;
    familyfund-production) target=production; site=familyfunds.app; port=8000; backup=backups ;;
    *) die "Expected a dedicated FamilyFund deploy account" ;;
esac
[[ ${SSH_ORIGINAL_COMMAND:-} =~ ^deploy\ ([a-f0-9]{40})\ ([a-f0-9]{64})$ ]] || die "Expected deploy <commit> <sha256>"
revision=${BASH_REMATCH[1]}
checksum=${BASH_REMATCH[2]}
base=/srv/$user
env_file=/etc/$user/.env
role=familyfund_$target
units=("$user-web.service")
if [[ $target == staging || -f /etc/familyfund-production.live ]]; then
    units+=("$user-queue.service" "$user-schedule.timer")
fi

cd "$base"
exec 9>.deploy.lock
flock -n 9 || die "Another $target deployment is running"
for setting in APP_ENV="$target" APP_DEBUG=false APP_URL="https://$site" \
    SERVER_HOST=127.0.0.1 SERVER_PORT="$port" FILESYSTEM_DISK=s3 AWS_BUCKET="familyfunds-go-$target"; do
    grep -Fxq "$setting" "$env_file" || die "Incorrect $target setting: ${setting%%=*}"
done
grep -Eq "^DATABASE_URL=postgres://$role:[a-f0-9]{64}@127\\.0\\.0\\.1:5432/$role\\?sslmode=disable$" "$env_file" \
    || die "Refusing to migrate a different database"
keys=(APP_KEY BACKUP_ARCHIVE_PASSWORD AWS_ENDPOINT AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY)
if [[ $target == production ]]; then
    grep -Fxq 'AWS_BACKUP_BUCKET=familyfunds-go-production-backups' "$env_file" || die "Incorrect backup bucket"
    if [[ -f /etc/familyfund-production.live ]]; then
        grep -Eq '^PAYSTACK_RESTRICTED_KEY=rk_[A-Za-z0-9_-]+$' "$env_file" || die "Set the restricted Paystack API key"
        if grep -q '^PAYSTACK_RESTRICTED_KEY=rk_test_' "$env_file"; then
            die "Refusing a test key in production"
        fi
        grep -Eq '^PAYSTACK_WEBHOOK_SIGNING_SECRET=whsec_[A-Za-z0-9_-]+$' "$env_file" || die "Set the Paystack webhook signing secret"
        keys+=(OPENAI_API_KEY
            WHATSAPP_ACCESS_TOKEN WHATSAPP_APP_SECRET WHATSAPP_WEBHOOK_VERIFY_TOKEN CLOUDFLARE_MAIL_TOKEN
            CLOUDFLARE_MAIL_ACCOUNT_ID VAPID_PRIVATE_KEY VAPID_PUBLIC_KEY)
    fi
fi
for key in "${keys[@]}"; do
    grep -Eq "^$key=.+$" "$env_file" || die "Set $key in $env_file"
done
if grep -q '^AWS_ENDPOINT=.*ACCOUNT_ID' "$env_file"; then
    die "Replace the R2 endpoint placeholder"
fi

previous=
if [[ -L current ]]; then
    previous=$(readlink -e current)
    [[ $previous == "$base/releases/"* && -x $previous/app ]] || die "Invalid current release"
fi
work=$(mktemp -d "$base/.deploy.XXXXXXXX")
release=$(mktemp -d "$base/releases/$revision.XXXXXXXX")

activate() {
    ln -s "$1" "$work/next"
    mv -Tf "$work/next" "$base/current"
}

healthy() {
    local unit code
    for unit in "${units[@]}"; do
        systemctl is-active --quiet "$unit" || return 1
    done
    code=$(curl -s --max-time 4 -o /dev/null -w '%{http_code}' -H "Host: $site" "http://127.0.0.1:$port/up") || return 1
    [[ $code == 200 ]] || return 1
    code=$(curl -s --max-time 5 -o /dev/null -w '%{http_code}' --resolve "$site:443:127.0.0.1" \
        --cacert /etc/nginx/tls/cloudflare-origin-rsa.pem "https://$site/up") || return 1
    [[ $code == 200 ]]
}

wait_for_health() {
    local attempt
    for ((attempt=0; attempt<30; attempt++)); do
        if healthy; then
            return 0
        fi
        sleep 1
    done
    return 1
}

# shellcheck disable=SC2329 # Invoked by the EXIT trap.
cleanup() {
    local result=$1
    set +e
    cd "$base" || exit 1
    if (( result != 0 )); then
        if [[ $(readlink current) == "$release" ]]; then
            echo "Activation failed. Database migrations are forward-only." >&2
            if [[ -n $previous ]]; then
                if activate "$previous" && sudo -n /usr/bin/systemctl restart "${units[@]}" && wait_for_health; then
                    echo "Restored the previous release and verified /up." >&2
                else
                    echo "Could not restore a healthy release. Check systemd." >&2
                fi
            else
                sudo -n /usr/bin/systemctl stop "${units[@]}"
                unlink current
            fi
        fi
        if [[ $(readlink current) != "$release" ]]; then
            rm -rf -- "$release"
        fi
    fi
    rm -rf -- "$work"
    exit "$result"
}
trap 'cleanup "$?"' EXIT
trap 'exit 1' HUP INT TERM

echo "Receiving $target revision $revision"
cat > "$work/release.tar.gz"
printf '%s  %s\n' "$checksum" "$work/release.tar.gz" | sha256sum --check --status || die "Release checksum mismatch"
tar -xzf "$work/release.tar.gz" --no-same-owner -C "$release"
cd "$release"
[[ -x app && -s public/build/manifest.json && -s ml/payment-risk/uv.lock ]] || die "Incomplete release"
[[ $(cat REVISION) == "$revision" ]] || die "Unexpected release revision"
"/opt/$user-uv/bin/uv" sync --project ml/payment-risk --python /usr/bin/python3.12 --frozen --no-dev
ln -s "$env_file" .env
ln -s "$base/storage" storage

# Do not inherit a login shell's database or server overrides.
run_app() {
    env -i HOME="$HOME" PATH=/usr/local/bin:/usr/bin:/bin ./app "$@"
}
run_app backup:run --only-db --only-to-disk="$backup" --filename-suffix="before-${revision:0:12}"
run_app migrate --force
run_app queue:restart
activate "$release"
sudo -n /usr/bin/systemctl restart "${units[@]}"
wait_for_health || die "$target services or /up failed after 30 attempts"
echo "$target $revision healthy (HTTP 200 from Go and Nginx)"

# Retain the previous release for a manual code rollback.
find "$base/releases" -mindepth 1 -maxdepth 1 -type d -regextype posix-extended \
    -regex '.*/[a-f0-9]{40}\.[[:alnum:]]{8}' ! -path "$release" ! -path "$previous" \
    -exec rm -rf -- {} + || echo "Could not prune old releases" >&2
