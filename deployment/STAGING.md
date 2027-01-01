# Move staging.familyfunds.app to Hetzner

Complete steps 1 to 4 **before merging `dev` into `staging`**. The merge starts the deployment. Keep the existing Cloudflare redirect until the new origin passes step 5.

This setup starts with an empty PostgreSQL database. It does not import D1 records or copy existing R2 objects. For an existing installation, restore verified staging data separately. Leave `main`, the apex, `www`, `cloudflare-staging`, the D1 services, and the existing GitHub environments unchanged.

## 1. Prepare the CX23 and deploy key

1. Create an Ubuntu 24.04 LTS x86-64 CX23 with a public IPv4 address and your administrator SSH key. Use UTC.
2. Attach a [Hetzner firewall](https://docs.hetzner.com/cloud/firewalls/overview/). Allow SSH on TCP 22 from your administrator address and the deployment runner. GitHub-hosted runner addresses can change. Use a runner with fixed egress if you restrict SSH by source. Allow TCP 80 and 443 from [Cloudflare's IPv4 and IPv6 ranges](https://www.cloudflare.com/ips/). Keep 5432 and 8001 closed to the Internet.
3. In the Hetzner console, run `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`. Match this fingerprint on your first SSH connection. Confirm key login works before disabling SSH password login. If the host key changes later, verify the reason and fingerprint in the console before updating your local trust record and `SSH_HOST_KEY`.
4. On your workstation, run these commands from the repository. Replace the example address. Use a new key path if this one exists.

```bash
export SERVER_HOST=192.0.2.10
export KEY="$HOME/.ssh/familyfund-hetzner-staging"
export REPO=hussain4real/contribution-tracker
ssh -o HostKeyAlgorithms=ssh-ed25519 "root@$SERVER_HOST" 'uname -m'
ssh-keygen -t ed25519 -N '' -C github-familyfund-staging -f "$KEY"
scp "$KEY.pub" "root@$SERVER_HOST:/root/github-staging.pub"
git fetch origin dev
git archive origin/dev deployment |
	ssh "root@$SERVER_HOST" 'install -d -m 0700 /root/ff-setup && tar -xf - -C /root/ff-setup'
```

The server must report `x86_64`. The archive includes the shared Nginx rules for legacy links. The installer selects staging by default. Keep the private key on the workstation until you save it in GitHub. The deploy key accepts only the release command. Use your administrator key for server maintenance.

## Trial welcome email

Keep staging on `MAIL_MAILER=log`. Check the new migration and use a separate synthetic database with log capture for both verification orders, repeated dispatch and duplicate protection. Leave production history out of staging. Set `TRIAL_WELCOME_FROM` to the UTC rollout timestamp in RFC3339 format, restart the queue worker and run `./app trials:dispatch-welcomes --dry-run` from the release directory. Check the scheduler and worker. See the [production safeguards](PRODUCTION.md#trial-welcome-email) before promotion.

## WhatsApp receipt reader

Fresh installs include Tesseract with English data. On an existing Ubuntu host, install `sudo apt-get install --no-install-recommends tesseract-ocr tesseract-ocr-eng` once. Check `sudo -u familyfund-staging tesseract --list-langs` for `eng`. Exercise a synthetic receipt through the isolated queue before promotion. A missing reader falls back to manual entry.

## WhatsApp voice runtime

The fresh server installer includes the offline speech engine. On an existing staging server, copy the reviewed deployment bundle as above, then run `sudo bash /root/ff-setup/deployment/setup-voice.sh staging`. Run this again when the renderer, model or requirements change. It checks the pinned wheels and [KittenTTS Micro model and voices](https://huggingface.co/KittenML/kitten-tts-micro-0.8/tree/1ccf72b2c2048fd17efac7de2fab32d10e225084), renders a sample as the staging user and sets `WHATSAPP_VOICE_DIR` to `/opt/familyfund-staging-voice/current` through systemd. The next deployment restarts the web and queue services with that setting.

For an integration test, use a disposable database, synthetic members and simulated WhatsApp and AI endpoints. Verify a signed short mono Ogg Opus note gets private text by default. With spoken replies enabled, test an open question such as “How can we make our family meetings welcoming?” and a balance lookup. Each should return private text followed by one playable voice note. Check that replaying the webhook, typing a question, requesting a transaction preview and disabling speech do not produce additional audio. For a conversational voice note, expect a transcription, a model call and one local speech event in AI Usage. Only the first two count toward the AI quota. Keep production credentials out of staging. Without a renderer, the assistant still answers in text.

Ask “Who hasn’t paid for December?” as an officer with report and member access. Check that the audio gives the month and count within the assigned branches and the names appear only in text. Simulate a `played` receipt followed by a delayed `read` receipt. Verify that the status stays **Played** and the message counts once. Disable speech and check for one `WhatsApp spoken reply skipped` log with reason `not_enabled` and no message content.

## 2. Install TLS and provision staging

1. SSH to the VPS as root. Generate the staging private key and certificate request once.

```bash
install -d -m 0755 /etc/nginx/tls
umask 077
openssl req -new -newkey rsa:2048 -nodes \
	-keyout /etc/nginx/tls/staging.familyfunds.app.key \
	-out /root/staging.csr -subj '/CN=staging.familyfunds.app' \
	-addext 'subjectAltName=DNS:staging.familyfunds.app'
cat /root/staging.csr
```

2. In Cloudflare, select `familyfunds.app`. Open **SSL/TLS → Origin Server → Create Certificate**. Choose **Use my private key and CSR**. Paste only the CSR. Select only `staging.familyfunds.app` and use the RSA [Origin CA](https://developers.cloudflare.com/ssl/origin-configuration/origin-ca/). Save the PEM certificate on the VPS at `/etc/nginx/tls/staging.familyfunds.app.pem`. Record its expiration date.
3. Run the installer as root.

```bash
bash /root/ff-setup/deployment/setup-server.sh /root/github-staging.pub
```

The installer checks the certificate, configures Nginx and systemd, and creates the PostgreSQL role and database. The first release starts the services. CI compiles Go and builds the frontend. The server uses Python 3.12 and pinned `uv` for the offline ML package.

## 3. Configure private R2 storage and the server environment

1. In **R2 Object Storage**, create the private bucket `familyfunds-go-staging` with the default jurisdiction. Leave public access off. Under **Manage API Tokens**, create an [Object Read and Write token](https://developers.cloudflare.com/r2/api/s3/tokens/) scoped to this bucket alone.
2. Run `sudoedit /etc/familyfund-staging/.env` on the server. Fill in `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` from the S3 credential pair. Set `AWS_ENDPOINT=https://<ACCOUNT_ID>.r2.cloudflarestorage.com` with your account ID. Keep `AWS_DEFAULT_REGION=auto` and `AWS_USE_PATH_STYLE_ENDPOINT=true`.
3. Preserve the generated `APP_KEY`, `DATABASE_URL`, and `BACKUP_ARCHIVE_PASSWORD`. Save the keys and backup password in a password manager outside the VPS. Keep the file owned by `root:familyfund-staging` with mode `0640`. The application's `SERVER_HOST` must remain `127.0.0.1`.
4. Keep `MAIL_MAILER=log` and leave external integrations blank until you have test credentials. The login and registration pages are public. Use synthetic data and keep live webhooks off this host.

The app sends private files to the staging bucket, including uploads saved under the disk name `local`. Encrypted PostgreSQL archives go under `familyfund-staging/` before migration and daily at 02:10 UTC. Cleanup runs at 03:10 UTC. The archives contain the database only. They do not provide a second copy of R2 objects.

## 4. Configure the GitHub environment

In [repository settings](https://github.com/hussain4real/contribution-tracker/settings/environments), create `hetzner-staging`. Under **Deployment branches and tags**, choose **Selected branches and tags**. Add one **Branch** rule for `staging`. Leave the existing `staging` environment for D1. [GitHub environment settings](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments) control which branches can read the secrets.

From the same workstation shell, set two environment secrets and two variables. `SSH_HOST_KEY` is the server's public host key obtained over the verified administrator connection.

```bash
gh secret set SERVER_HOST --repo "$REPO" --env hetzner-staging --body "$SERVER_HOST"
gh secret set SSH_PRIVATE_KEY --repo "$REPO" --env hetzner-staging < "$KEY"
HOST_KEY=$(ssh "root@$SERVER_HOST" 'cut -d" " -f1,2 /etc/ssh/ssh_host_ed25519_key.pub')
gh variable set SSH_HOST_KEY --repo "$REPO" --env hetzner-staging --body "$HOST_KEY"
gh variable set STAGING_PRE_CUTOVER --repo "$REPO" --env hetzner-staging --body true
```

`STAGING_PRE_CUTOVER=true` skips only the public check while the Worker still redirects requests. The server always checks Go and Nginx. Keep the app key, database credentials, and R2 credentials on the VPS.

## 5. Deploy and verify before changing DNS

1. Merge the reviewed `dev` pull request into `staging`. Watch **Actions → Deploy Hetzner staging**. The workflow rejects any revision behind the current staging tip. It checks the archive, syncs the locked ML dependencies, writes a backup, runs migrations, signals the queue, switches `current`, and restarts the staging services.
2. If the first run fails, fix the cause and [rerun the latest staging run](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs) with `gh run rerun RUN_ID --repo "$REPO"`. Rerun the entire workflow if the artifact expired. GitHub requires the workflow on the default branch for [manual dispatch](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow). Keep `main` unchanged.
3. On the VPS, check the revision and services. Seed the plan catalog once on the new database. Do not reseed customized plans.

```bash
cd /srv/familyfund-staging/current
cat REVISION
systemctl is-active familyfund-staging-web familyfund-staging-queue familyfund-staging-schedule.timer
systemctl list-timers familyfund-staging-schedule.timer
sudo -u familyfund-staging ./app db:seed platform_plans --force
sudo -u familyfund-staging ./app backup:run --only-db --only-to-disk=s3 --isolated
sudo -u familyfund-staging ./app backup:monitor
sudo -u familyfund-staging ./ml/payment-risk/.venv/bin/payment-risk --help
```

4. Check Nginx on the VPS with the staging hostname and the Origin CA. Expect `200` for both `/up` and `/login`. A signed-out request to `/settings/profile` should redirect to `/login`.

```bash
site=staging.familyfunds.app
origin=(curl -sS --resolve "$site:443:127.0.0.1" --cacert /etc/nginx/tls/cloudflare-origin-rsa.pem -o /dev/null -w '%{http_code} %{redirect_url}\n')
"${origin[@]}" "https://$site/up"
"${origin[@]}" "https://$site/login"
"${origin[@]}" "https://$site/settings/profile"
```

If any check fails, keep the Worker route in place. Inspect `journalctl -u familyfund-staging-web -u familyfund-staging-queue -u familyfund-staging-schedule --since '15 minutes ago'`. Verify a new encrypted archive exists in R2 before switching traffic.

## 6. Switch only the staging hostname

1. Record the existing proxied CNAME `staging → d1-staging.familyfunds.app` and the Worker route `staging.familyfunds.app/* → familyfunds-hostname-redirects`. Stop if either has changed unexpectedly.
2. In Cloudflare **Rules → Configuration Rules**, create a [hostname-specific SSL rule](https://developers.cloudflare.com/rules/configuration-rules/settings/#ssl) matching `(http.host eq "staging.familyfunds.app")`. Set **SSL → Strict** for validated [Full (strict) TLS](https://developers.cloudflare.com/ssl/origin-configuration/ssl-modes/full-strict/). Leave the zone-wide SSL setting unchanged.
3. Under **DNS → Records**, replace only the staging CNAME with a [proxied A record](https://developers.cloudflare.com/dns/manage-dns-records/how-to/create-dns-records/). Use name `staging`, the CX23 IPv4 address, **Proxied**, and **Auto** TTL. Keep the redirect route until the new record is saved.
4. In **Workers & Pages → familyfunds-hostname-redirects → Settings → Domains & Routes**, remove only [the route](https://developers.cloudflare.com/workers/configuration/routing/routes/) `staging.familyfunds.app/*`. Preserve `www.familyfunds.app/*` on the same Worker. Leave `d1-staging.familyfunds.app/*` on `familyfunds-d1-web-v2`. Do not delete or redeploy either Worker.
5. On the workstation, check the public responses without following redirects. Expect `200` for both `/up` and `/login`. A `307` to D1 means the redirect is still active.

```bash
curl -sS -o /dev/null -w '%{http_code} %{redirect_url}\n' https://staging.familyfunds.app/up
curl -sS -o /dev/null -w '%{http_code} %{redirect_url}\n' https://staging.familyfunds.app/login
```

6. After both checks pass, enable the public health check for subsequent deployments.

```bash
gh variable set STAGING_PRE_CUTOVER --repo "$REPO" --env hetzner-staging --body false
```

7. Register a test account, upload a test file, and download a PDF report. Check the staging bucket and the queue logs. To run the real PDF test from a checkout with Chromium installed, use `STAGING_TEST_CHROMIUM=/snap/bin/chromium go test ./tests/feature -run '^TestStagingChromiumReport$' -count=1`.

## Recover staging

- **Failed release.** The deploy script restores the preceding release after a failed activation and checks its health. A failed first activation stops the staging services. Laravel migrations are forward-only. Keep schema changes compatible with the previous binary. Restore a backup into an isolated database first if data recovery is necessary.
- **Failed cutover.** Reattach `staging.familyfunds.app/*` to `familyfunds-hostname-redirects` first. Restore the proxied CNAME to `d1-staging.familyfunds.app`. Remove only the new staging SSL rule and reset `STAGING_PRE_CUTOVER` to `true`. Verify the `307` and its destination. Preserve the PostgreSQL database and R2 objects for review. The two applications do not synchronize writes.
- **Runtime configuration changes.** Repeat the deployment bundle upload and installer after reviewing changes to the root-owned scripts or units. The installer preserves existing keys and the environment file. It refreshes Cloudflare's trusted proxy ranges. Restart the staging units after changes to the environment or service files.

## Keep capacity separate on the shared CX23

The default installer target is `familyfund-staging`. The user slice caps the services, SSH deployment, and Chromium together at 1152 MiB and one CPU. The web and queue processes each have a 640 MiB ceiling. The scheduler has a 384 MiB ceiling.

Check peak use with `systemctl show "user-$(id -u familyfund-staging).slice" -p MemoryCurrent -p MemoryPeak -p MemoryMax`. [Production](PRODUCTION.md) has a separate account, slice, database, keys, origin certificate and storage. The staging workflow cannot activate production.
