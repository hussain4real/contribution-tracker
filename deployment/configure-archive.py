#!/usr/bin/env python3
"""Configure private production backups from a single rclone Drive remote."""

import configparser
import os
import pwd
import re
import subprocess
import sys
import tempfile
from pathlib import Path


def main():
    if os.geteuid() != 0 or sys.stdin.isatty():
        sys.exit("Run as root with a private Drive configuration on stdin.")
    os.umask(0o077)
    source = configparser.ConfigParser(interpolation=None)
    try:
        source.read_file(sys.stdin)
    except configparser.Error:
        sys.exit("Could not parse the private Drive configuration.")
    if source.sections() != ["offsite"] or source["offsite"].get("type") != "drive":
        sys.exit("Expected a single [offsite] Google Drive remote.")
    env = dict(
        line.split("=", 1)
        for line in Path("/etc/familyfund-production/.env").read_text().splitlines()
        if line and not line.startswith("#") and "=" in line
    )
    if (
        env["APP_ENV"] != "production"
        or env["AWS_BUCKET"] != "familyfunds-go-production"
        or env["AWS_BACKUP_BUCKET"] != "familyfunds-go-production-backups"
        or not re.fullmatch(r"https://[a-f0-9]{32}\.r2\.cloudflarestorage\.com", env["AWS_ENDPOINT"])
        or not re.fullmatch(r"[a-f0-9]{64}", env["BACKUP_ARCHIVE_PASSWORD"])
        or not env["AWS_ACCESS_KEY_ID"]
        or not env["AWS_SECRET_ACCESS_KEY"]
    ):
        sys.exit("Check the production R2 settings and generated backup password.")

    source["r2"] = {
        "type": "s3",
        "provider": "Cloudflare",
        "access_key_id": env["AWS_ACCESS_KEY_ID"],
        "secret_access_key": env["AWS_SECRET_ACCESS_KEY"],
        "endpoint": env["AWS_ENDPOINT"],
        "region": "auto",
        "no_check_bucket": "true",
    }
    password = subprocess.check_output(
        ["/usr/bin/rclone", "obscure", "-"],
        input=env["BACKUP_ARCHIVE_PASSWORD"] + "\n",
        text=True,
    )
    source["vault"] = {
        "type": "crypt",
        "remote": "r2:familyfunds-go-production-backups/encrypted-files",
        "password": password.strip(),
    }
    user = pwd.getpwnam("familyfund-archive")
    folder = Path("/var/lib/familyfund-production-archive")
    target = folder / "rclone.conf"
    if target.exists():
        sys.exit("An archive configuration already exists. Preserve it before changing keys.")
    with tempfile.NamedTemporaryFile(mode="w", dir=folder, delete=False) as out:
        source.write(out)
        os.fchown(out.fileno(), user.pw_uid, user.pw_gid)
    os.replace(out.name, target)


if __name__ == "__main__":
    main()
