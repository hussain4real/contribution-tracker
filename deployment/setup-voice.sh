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

# Pin the model and voices together. Rendering never needs network access.
model=https://huggingface.co/KittenML/kitten-tts-micro-0.8/resolve/1ccf72b2c2048fd17efac7de2fab32d10e225084
release=$(cat "$0" "$dir/requirements.txt" "$dir/speak.py" | sha256sum | cut -c1-16)
install -d -m 0750 -o root -g "$user" "$base"
cd "$base"
tmp=$(mktemp -d "$base/install.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
if [[ ! -d $release ]]; then
    "$uv" --no-config venv --python /usr/bin/python3.12 "$tmp"
    "$uv" --no-config pip install --python "$tmp/bin/python" --only-binary :all: --require-hashes -r "$dir/requirements.txt"
    fetch_voice_asset() {
        curl -fsSL --proto '=https' --retry 3 --max-time 180 "$model/$1" -o "$tmp/$2"
    }
    fetch_voice_asset kitten_tts_micro_v0_8.onnx voice.onnx
    fetch_voice_asset voices.npz voices.npz
    (
        cd "$tmp"
        sha256sum --check <<'HASHES'
95481626fee1ba70ce683e69c534fc7cb38433c46ce42d3abbeafb4b9f1a4123  voice.onnx
112710c1be8ad0e967c190fb0fd95cbe5848ec4791b93209f20b28b7da20dac1  voices.npz
HASHES
    )
    printf '%s\n' 'kitten-tts-micro-0.8' > "$tmp/model.txt"
    install -m 0644 "$dir/speak.py" "$tmp/speak.py"
    chgrp "$user" "$tmp"
    chmod 0750 "$tmp"
    mv "$tmp" "$release"
fi
(
    cd "$release"
    printf "You've paid 4,000 naira so far. That leaves 2,000 naira for January." |
        runuser -u "$user" -- timeout 14 env -i OPENBLAS_NUM_THREADS=1 ./bin/python -I -B speak.py |
        python3 -c 'import sys; b=sys.stdin.buffer.read(); assert b.startswith(b"OggS") and b[28:36]==b"OpusHead" and len(b)>1024'
)
ln -s "$release" "$tmp.next"
mv -Tf "$tmp.next" current
install -d "/etc/systemd/system/$user-.service.d"
printf '[Service]\nEnvironment=WHATSAPP_VOICE_DIR=%s/current\n' "$base" > "/etc/systemd/system/$user-.service.d/voice.conf"
systemctl daemon-reload
echo "Offline speech ready for $user on next service start"
