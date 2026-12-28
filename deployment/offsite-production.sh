#!/usr/bin/env bash
set -euo pipefail
umask 077

export RCLONE_CONFIG=/var/lib/familyfund-production-archive/rclone.conf
[[ $(id -un) == familyfund-archive && -s $RCLONE_CONFIG ]]
files=r2:familyfunds-go-production
archives=r2:familyfunds-go-production-backups
drive=offsite:FamilyFund/hetzner-production
stamp=$(date -u +%Y%m%dT%H%M%SZ)
flags=(--transfers 2 --checkers 3 --retries 3 --contimeout 10s --timeout 60s --log-level ERROR)

# Private uploads are encrypted before they leave the application bucket.
rclone copy "$files" vault:current --backup-dir "vault:history/$stamp" "${flags[@]}"
rclone check "$files" vault:current --one-way --download "${flags[@]}"

snapshots=$(rclone lsf "$archives/familyfund-production" --files-only --include '*.zip' "${flags[@]}")
[[ -n $snapshots ]] || { echo "No PostgreSQL archives to copy." >&2; exit 1; }
flags+=(--tpslimit 3 --tpslimit-burst 1 --drive-pacer-burst 1 --low-level-retries 12)
for prefix in familyfund-production encrypted-files; do
    rclone copy "$archives/$prefix" "$drive/$prefix" --backup-dir "$drive/previous/$stamp/$prefix" "${flags[@]}"
    rclone check "$archives/$prefix" "$drive/$prefix" --one-way --download "${flags[@]}"
done
echo "Verified production file and database backups."
