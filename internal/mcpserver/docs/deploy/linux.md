# Deploy on Linux with systemd

Run the EmailAuthn binary as a systemd service on a Linux host, beside a PostgreSQL 18 you run, with no containers. The binary is static and carries the dashboard and these docs, so it is the only file the service needs.

## Files

Each [release on GitHub](https://github.com/MicahParks/emailauthn/releases) has a tarball for `linux_amd64` and one for `linux_arm64`, with `SHA256SUMS` beside them. A tarball holds the binary, the unit, the settings file, a drop-in for more secrets, and the license texts.

```bash
curl -fLO https://github.com/MicahParks/emailauthn/releases/download/v1.0.0/emailauthn_linux_amd64.tar.gz
curl -fLO https://github.com/MicahParks/emailauthn/releases/download/v1.0.0/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
tar -xzf emailauthn_linux_amd64.tar.gz
cd emailauthn_linux_amd64
sudo install -m 0755 emailauthn /usr/local/bin/emailauthn
sudo install -m 0644 emailauthn.service /etc/systemd/system/emailauthn.service
sudo install -d -m 0750 /etc/emailauthn /etc/emailauthn/credentials
sudo install -m 0640 emailauthn.env /etc/emailauthn/emailauthn.env
```

**The systemd files**

emailauthn.service:

```ini
[Unit]
Description=EmailAuthn
Documentation=https://emailauthn.com/docs/deploy/linux
Wants=network-online.target
After=network-online.target postgresql.service

[Service]
Type=exec
ExecStart=/usr/local/bin/emailauthn
EnvironmentFile=/etc/emailauthn/emailauthn.env
LoadCredential=database-url:/etc/emailauthn/credentials/database-url
LoadCredential=encryption-keys:/etc/emailauthn/credentials/encryption-keys
Environment=EMAILAUTHN_DATABASE_URL_FILE=%d/database-url
Environment=EMAILAUTHN_ENCRYPTION_KEYS_FILE=%d/encryption-keys
Restart=on-failure
RestartSec=5s
TimeoutStopSec=30s

DynamicUser=yes
UMask=0077
NoNewPrivileges=yes
CapabilityBoundingSet=
AmbientCapabilities=
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
PrivateUsers=yes
ProtectClock=yes
ProtectHostname=yes
ProtectKernelLogs=yes
ProtectKernelModules=yes
ProtectKernelTunables=yes
ProtectControlGroups=yes
ProtectProc=invisible
ProcSubset=pid
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
RemoveIPC=yes
DevicePolicy=closed
SystemCallArchitectures=native
SystemCallFilter=@system-service
SystemCallFilter=~@privileged @resources
SystemCallErrorNumber=EPERM

[Install]
WantedBy=multi-user.target
```

emailauthn.env:

```dotenv
# /etc/emailauthn/emailauthn.env, mode 0640, owned by root: the settings that
# are not secret. Secrets go in /etc/emailauthn/credentials/, one file each,
# which systemd hands the service with LoadCredential=.

EMAILAUTHN_PUBLIC_URL=https://auth.example.com
EMAILAUTHN_ADMINS=you@example.com

# Required: community, or free-trial with EMAILAUTHN_LICENSE_TRIAL_START; or a
# license key, as a credential (see the unit's drop-in in the docs).
EMAILAUTHN_LICENSE_FREE=
#EMAILAUTHN_LICENSE_TRIAL_START=2026-12-12

EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp
EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME=Example
EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST=smtp.example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT=587
EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME=auth@example.com

# The server listens on loopback for the reverse proxy on this host, which
# writes the client's address into this header.
EMAILAUTHN_LISTEN=127.0.0.1:8080
EMAILAUTHN_CLIENT_IP_HEADER=X-Forwarded-For
```

credentials.conf:

```ini
# /etc/systemd/system/emailauthn.service.d/credentials.conf: the secrets beyond
# the two the unit reads, each a file in /etc/emailauthn/credentials/.
[Service]
LoadCredential=smtp-password:/etc/emailauthn/credentials/smtp-password
Environment=EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD_FILE=%d/smtp-password
#LoadCredential=license-key:/etc/emailauthn/credentials/license-key
#Environment=EMAILAUTHN_LICENSE_KEY_FILE=%d/license-key
```

`emailauthn setup` builds these files filled in, on its manual path with systemd: the settings file, one credential file per secret with the encryption key generated, the drop-in when there are secrets beyond the two the unit reads, a `Caddyfile` when Caddy terminates TLS, and the commands that install them. Run `emailauthn setup` with this binary, on your own machine or on the host through an SSH tunnel, as [Build your files with setup](emailauthn://docs/self-hosting/quickstart.md#build-your-files-with-setup) says.

The unit runs the server as a user systemd creates for it (`DynamicUser=yes`), with no capabilities, a read-only view of the system, and a system call filter. `systemd-analyze security emailauthn.service` rates its exposure 1.1, OK.

## Database

Create a role and a database of its own on PostgreSQL 18:

```bash
sudo -u postgres psql -c "CREATE ROLE emailauthn LOGIN PASSWORD '$(openssl rand -hex 24 | tee /dev/stderr)'"
sudo -u postgres psql -c "CREATE DATABASE emailauthn OWNER emailauthn"
```

The first command prints the password once: note it for the database URL below. The server creates its schema in the empty database at its first start.

## Secrets

Each secret is a file in `/etc/emailauthn/credentials/`, readable only by root. systemd copies it into the service's own credentials directory at start (`LoadCredential=`), and the unit's `_FILE` variables name the copies, so the files in `/etc/emailauthn/credentials/` stay readable by root alone.

```bash
sudo sh -c 'umask 077
printf %s "postgres://emailauthn:PASSWORD@127.0.0.1:5432/emailauthn" > /etc/emailauthn/credentials/database-url
openssl rand -base64 32 > /etc/emailauthn/credentials/encryption-keys'
```

Keep a copy of the encryption key somewhere other than this host: a backup of the database is useless without it.

For more secrets, such as the SMTP password or a license key, write each to its own file and install the drop-in, which adds a `LoadCredential=` and a `_FILE` variable for each:

```bash
sudo install -D -m 0644 credentials.conf /etc/systemd/system/emailauthn.service.d/credentials.conf
```

Then fill in `/etc/emailauthn/emailauthn.env`: the public URL, the admins, the license, and system email.

Other settings go in the same file, such as `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true`, which writes security events to the journal, or `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` while a script provisions the instance. A secret among them gets a credential file and two lines in the drop-in, as the SMTP password has. For the security event webhook's URL and secret:

```ini
LoadCredential=security-events-webhook-url:/etc/emailauthn/credentials/security-events-webhook-url
Environment=EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL_FILE=%d/security-events-webhook-url
LoadCredential=security-events-webhook-secret:/etc/emailauthn/credentials/security-events-webhook-secret
Environment=EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET_FILE=%d/security-events-webhook-secret
```

[Deploy](emailauthn://docs/deploy.md#what-a-deployment-may-add) lists the settings a deployment may add.

## Deploy

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now emailauthn
```

## Check it

```bash
systemctl status emailauthn
journalctl -u emailauthn -n 50
curl http://127.0.0.1:8080/api/readyz
```

A server without a valid configuration exits, and the journal names every problem.

## TLS and client IP

The settings file binds the server to `127.0.0.1:8080` for a reverse proxy on the same host. [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md) has a Caddyfile and an nginx configuration; both write the client's address into `X-Forwarded-For`, which the settings file names in `EMAILAUTHN_CLIENT_IP_HEADER`.

## Upgrades

Download and unpack the new version's tarball as in [Files](#files), then:

```bash
sudo -u postgres pg_dump -Fc emailauthn > emailauthn-$(date +%F).dump
sudo install -m 0755 emailauthn /usr/local/bin/emailauthn
sudo systemctl restart emailauthn
```

Back up first: the new server migrates the schema at start, and an older one refuses a database a newer one has migrated. [Upgrades and backups](emailauthn://docs/self-hosting/upgrades-and-backups.md) covers restoring.
