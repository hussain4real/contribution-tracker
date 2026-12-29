#!/usr/bin/env bash
# Install the optional offline narrator for one FamilyFund environment.
set -euo pipefail
umask 022

[[ $EUID == 0 && $# == 1 && ( $1 == staging || $1 == production ) ]] || {
    echo "Usage: sudo $0 staging|production" >&2
    exit 1
}
[[ $(uname -m) == x86_64 ]]
user=familyfund-$1
dir=$(cd "$(dirname "$0")/voice" && pwd)
base=/opt/$user-voice
uv=/opt/$user-uv/bin/uv
[[ -x $uv ]]
id "$user" >/dev/null

# The model and both SHA-256 digests are pinned independently of the remote default branch.
model=https://huggingface.co/rhasspy/piper-voices/resolve/b35e8d70c72a6e090b48d2886a80bce91d8a9593/en/en_US/ljspeech/medium/en_US-ljspeech-medium.onnx
release=$(cat "$0" "$dir/requirements.txt" "$dir/speak.py" | sha256sum | cut -c1-16)
install -d -m 0750 -o root -g "$user" "$base"
cd "$base"
tmp=$(mktemp -d "$base/install.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
if [[ ! -d $release ]]; then
    "$uv" --no-config venv --python /usr/bin/python3.12 "$tmp"
    "$uv" --no-config pip install --python "$tmp/bin/python" --only-binary :all: --require-hashes -r "$dir/requirements.txt"
    for suffix in '' '.json'; do
        curl -fsSL --proto '=https' --retry 3 --max-time 180 "$model$suffix" -o "$tmp/voice.onnx$suffix"
    done
    (
        cd "$tmp"
        sha256sum --check <<'HASHES'
6f52a751e2349abe7a76735eb09dc1875298c77ea2342ffd2fef79ff81b87f22  voice.onnx
141d612cc0a95ed7efc1ca936b845c2364967f2e9217c5dbfcf69fc4d6c65860  voice.onnx.json
HASHES
    )
    install -m 0644 "$dir/speak.py" "$tmp/speak.py"
    chgrp "$user" "$tmp"
    chmod 0750 "$tmp"
    mv "$tmp" "$release"
fi
(
    cd "$release"
    printf 'Your contributions are paid in full.' |
        runuser -u "$user" -- env -i OPENBLAS_NUM_THREADS=1 ./bin/python -I -B speak.py |
        python3 -c 'import sys; b=sys.stdin.buffer.read(); assert b.startswith(b"OggS") and b[28:36]==b"OpusHead" and len(b)>1024'
)
ln -s "$release" "$tmp.next"
mv -Tf "$tmp.next" current
install -d "/etc/systemd/system/$user-.service.d"
printf '[Service]\nEnvironment=WHATSAPP_VOICE_DIR=%s/current\n' "$base" > "/etc/systemd/system/$user-.service.d/voice.conf"
systemctl daemon-reload
echo "Offline speech ready for $user on next service start"
