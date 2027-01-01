# FamilyFund production on Hetzner

Cloudflare proxies `familyfunds.app` to Nginx. The Go app listens on loopback. Changes reach production through a reviewed `staging` to `main` pull request. The [workflow](../.github/workflows/cloudflare.yml) tests the Cloudflare integrations and builds a Linux AMD64 release against temporary PostgreSQL and Nginx before it deploys. It never publishes the old Worker.

Both hosts redirect legacy family page links from `/{family}/…` to `/f/{family}/…` for GET and HEAD requests. Payment callback query strings survive the redirect. Install the [link rules](nginx/legacy-family-links.conf) alongside the site configuration using the setup script. Deploying an app release alone leaves Nginx unchanged.

The production workflow runs the full test suite on each main push. The [same tests](../.github/workflows/tests.yml) run daily at 03:00 UTC and on manual dispatch. GitHub retains the main branch Go coverage report for 30 days.

| Resource | Production | Staging |
| --- | --- | --- |
| Linux account | `familyfund-production` | `familyfund-staging` |
| Releases | `/srv/familyfund-production` | `/srv/familyfund-staging` |
| Environment | `/etc/familyfund-production/.env` | `/etc/familyfund-staging/.env` |
| HTTP port | 8000 | 8001 |
| Database and owner | `familyfund_production` | `familyfund_staging` |
| R2 files | `familyfunds-go-production` | `familyfunds-go-staging` |
| R2 backups | `familyfunds-go-production-backups` | `familyfunds-go-staging` |
| Aggregate memory cap | 1792 MiB | 1152 MiB |

## Trial welcome email

The scheduler runs `trials:dispatch-welcomes` every minute. The default blank `TRIAL_WELCOME_FROM` disables both discovery and delivery. Keep it blank through migration on first install. This setting does not start or extend a trial.

1. Reconcile confirmed prior sends **only** in the production database. Verify each family, admin membership and trial start against the original delivery record. Record each matched pair once in `family_trial_welcomes` with its actual trial start, status `manual` and the import timestamps. Leave `accepted_at` null if the original acceptance time is unknown. Never seed these rows on staging.
2. In the production release directory as the service user, test the reconciled cohort with a process-only timestamp and `./app trials:dispatch-welcomes --dry-run`. Verify the delivery row count and the absence of duplicate candidates. Do not persist a historical start time.
3. Set `TRIAL_WELCOME_FROM` once to the UTC rollout time in RFC3339 format. Keep the same value on later deployments. Restart the queue worker and check the dry run, timer, failed jobs and delivery counts. The scheduler and worker both check the current email verification, active admin membership and six-month free trial. A new verification, new admin membership or trial start since rollout can qualify. Reserved addresses and test or sample identities are skipped.
4. Clear the setting and restart the queue worker to pause. Restore the original rollout time to resume. Never remove an accepted or manual delivery to repeat a verification test.

`accepted` indicates that the mailer accepted the message. Only an explicit HTTP 429 allows a queue retry. Inspect `rate_limited` after retry exhaustion. Reconcile `uncertain` or stale `sending` records against provider history before any manual action. Never assume a timeout means the email failed.

## WhatsApp receipt reader

The shared host uses the same local Tesseract installation as staging. After staging verification, check `sudo -u familyfund-production tesseract --list-langs` for `eng`. On a separate host follow the [staging installation steps](STAGING.md#whatsapp-receipt-reader). Use only synthetic receipts and isolated provider capture for release checks.

## WhatsApp voice runtime

After verifying the same bundle on staging, run `sudo bash deployment/setup-voice.sh production` from a root-owned copy of the reviewed repository on an existing host. Fresh installs include this step. Repeat after changes to the renderer, model or requirements. Installation verifies the pinned dependencies, renders a synthetic sample as the production user and selects a version under `/opt/familyfund-production-voice/current`. The next deployment applies the systemd `WHATSAPP_VOICE_DIR` setting to the web and queue processes.

Voice notes use the existing WhatsApp credentials and AI transcription provider. The opt-in Rosie voice runs KittenTTS Micro 0.8 offline and needs no additional API key. After the full private text, the renderer can receive a short excerpt of a validated chat answer, a clarification or an authorized financial summary over stdin. Typed questions, transaction previews and confirmations stay text-only. Speech uses the English voice and skips unsupported scripts. Each sent audio reply uses one WhatsApp message. Local speech adds no AI request to the monthly quota.

Check the deployed revision, migration, renderer directory and queue health. Test the binary with an isolated database and fake providers before any approved live message. In Platform Admin → AI Usage, filter by WhatsApp and Spoken reply to check rendering. Check delivery separately in Platform Admin → WhatsApp. **Played** confirms delivery and counts once toward the WhatsApp allowance, even if a read or sent receipt arrives later.

For a missing voice reply, search the queue journal for `WhatsApp spoken reply skipped`. The `reason` distinguishes consent and privacy decisions, quota limits, rendering problems, upload failures and send failures. The opaque `speech_event_id` matches the AI usage event ID if rendering ran. Skipping before rendering creates no speech usage. Keep message contents, phone numbers and raw provider IDs out of diagnostics.

To pause spoken replies while retaining text answers, remove only the `voice.conf` drop-in in `/etc/systemd/system/familyfund-production-.service.d/`, reload systemd and restart the production web and queue services during an approved release.

## Prepare a closed origin

1. On the CX23, restrict inbound HTTP and HTTPS to Cloudflare's published networks. Preserve administrative SSH. Generate a separate RSA key and CSR with the exact apex as the subject and SAN. Follow the [Origin CA instructions](https://developers.cloudflare.com/ssl/origin-configuration/origin-ca/) to install the certificate and key in `/etc/nginx/tls/familyfunds.app.{pem,key}`. Keep the key root-only.
2. Copy the reviewed `deployment/` tree to a root-owned folder. Supply a unique Ed25519 public deploy key and run the installer as root. A missing target argument selects staging.

```bash
bash deployment/setup-server.sh /root/github-production.pub production
sudoedit /etc/familyfund-production/.env
```

3. Keep the generated database URL and backup password. Preserve the production application key for existing two-factor enrollments and the original VAPID key pair. Configure both private R2 buckets with an object-only credential limited to those buckets. Use the production Cloudflare Email Sending account, token and verified sender. Use the live [restricted Paystack API key](https://paystack.com/docs/v2/developer-tools/integration/api-keys) in `PAYSTACK_RESTRICTED_KEY` and the separate [signing secret](https://paystack.com/docs/v2/developer-tools/integration/webhooks) in `PAYSTACK_WEBHOOK_SIGNING_SECRET`. FamilyFund starts hosted checkout on the server and the browser follows Paystack’s checkout URL. Keep both values on the server. Set the webhook URL to `https://familyfunds.app/webhooks/paystack`. Configure the WhatsApp fields and OpenAI key. See [the example](.env.production.example). Keep secrets out of artifacts, commits and logs. Retain recovery credentials separately from the machine.
4. Supply a private rclone configuration containing a single Google Drive remote named `offsite`. The setup utility creates a separate backup account configuration, including the encrypted file destination. Protect that configuration like the original credentials.

```bash
python3 deployment/configure-archive.py < /root/offsite.conf
```

5. In GitHub, create the environment `hetzner-production` with only the branch `main` allowed to deploy. Set environment secrets `SERVER_HOST` and `SSH_PRIVATE_KEY` and variable `SSH_HOST_KEY` containing the first two fields of the server's verified Ed25519 host public key. Set `PRODUCTION_PRE_CUTOVER=true` for initial deployment. Never repurpose the staging key or the legacy Cloudflare token.
6. Merge only after the required checks pass. The SSH forced command restricts the target by Linux account. It backs up PostgreSQL before migrations, swaps the release symlink, restarts the services and checks Go and Nginx. Until root creates `/etc/familyfund-production.live`, only the web service starts. External requests receive 503. The GitHub variable only controls the public probe.

## Cut over the apex

Run the origin checks on the server. Check both the response code and the `X-FamilyFund-Origin: go` header.

```bash
cd /srv/familyfund-production/current
cat REVISION
curl -fsS -D - -o /dev/null --resolve familyfunds.app:443:127.0.0.1 \
  --cacert /etc/nginx/tls/cloudflare-origin-rsa.pem https://familyfunds.app/up
systemctl is-active familyfund-production-web
```

1. Rehearse with a verified production backup in a disposable database. Compare business rows, monetary values, account access, two-factor data, family links, identifiers and private file hashes. Exclude PHP sessions, remember tokens, reset tokens, retired OAuth grants, jobs, runtime locks and the PHP migration ledger. Keep the D1 backup and original private bucket.
2. Record the prior DNS, Worker route, cron, queue status and D1 bookmark. Enable strict TLS for this hostname. Update only the proxied apex A record while the old Worker route still serves traffic. Check that the old app remains available.
3. Pause the legacy maintenance schedule. Drain active work and confirm no outstanding webhook deliveries. Remove the apex Worker route with the new origin still closed. Confirm the write freeze and record the final D1 bookmark. Leave `www` and both staging hosts unchanged.
4. Export the final D1 business tables and sequence state, reconcile files again, then rehearse that exact snapshot. Import transactionally into the empty production schema under a deployment lock. Keep foreign keys active and reseed sequences. Verify all records, totals and Go account lookups, check for intervening D1 writes and make an encrypted PostgreSQL backup before enabling traffic.
5. With all integrations ready, open the origin and start the background services. Remove `PRODUCTION_PRE_CUTOVER` from the GitHub environment. Verify the public login, session security, release assets, webhooks, scheduled work and private backups.

```bash
install -o root -g root -m 0644 /dev/null /etc/familyfund-production.live
systemctl start familyfund-production-queue familyfund-production-schedule.timer familyfund-production-offsite.timer
curl -fsS -D - -o /dev/null https://familyfunds.app/up
curl -fsS -o /dev/null -w '%{http_code}\n' https://familyfunds.app/login
```

## Recovery and backups

Before the new origin accepts writes, restore the original Worker route, DNS and maintenance schedule if the import fails. Once PostgreSQL has accepted writes, keep it authoritative. Restoring traffic to a stale D1 copy would lose new records. For a code rollback, restore the previous compatible release symlink and restart the services. Database migrations are forward-only.

PostgreSQL backups run at 23:30 UTC. Cleanup runs at 00:15 UTC. At 00:30 UTC the archive service copies private files into an encrypted R2 destination, checks their contents and copies both encrypted backup sets into `FamilyFund/hetzner-production` on Drive. It preserves earlier versions and never mirrors deletions. Monitor capacity, check the systemd result and periodically restore an archive into a disposable database. The app checks database backup health at 05:00 UTC.

```bash
cd /srv/familyfund-production/current
sudo -u familyfund-production ./app backup:monitor
systemctl list-timers 'familyfund-production-*'
systemctl show familyfund-production-offsite.service -p Result -p ExecMainStatus
systemctl show "user-$(id -u familyfund-production).slice" -p MemoryPeak -p MemoryMax
```
