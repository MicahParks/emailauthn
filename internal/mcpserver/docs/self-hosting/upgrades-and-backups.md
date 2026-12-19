# Upgrades and backups

All of an instance's state is in PostgreSQL, plus a handful of environment variables. An upgrade is a new image, and a backup is a database dump and those variables.

## Upgrading

```bash
docker compose pull
docker compose up -d
```

There is no migration command to run. When the new server starts, it brings the database schema up to its own version before it serves anything.

- Migrations run inside one transaction, under a lock. If one fails, nothing is changed and the server exits with the error.
- Several replicas started together are safe: one migrates and the others wait.
- A server refuses to start against a database that a **newer** version has already migrated. To go back to an older image, restore the backup you took before upgrading.
- A server refuses to start against a database that already holds tables it did not create. Give EmailAuthn a database of its own.
- When an upgrade's migration removes or rewrites data, its release notes say what changes.

So, before every upgrade: back up the database. `emailauthn check` against the new image says what the next start will do, such as `database: reachable, at schema version 3; the next start migrates it to 4`, without changing anything:

```bash
docker compose run --rm emailauthn check
```

To stay on a known version, pin the image tag in `compose.yaml` instead of using `latest`, and change the tag when you choose to upgrade. The dashboard's instance page shows the version that is running, and `emailauthn version` prints it for an image:

```bash
docker run --rm micahparks/emailauthn version
```

### API compatibility

The product API, `emailauthn.v1`, and the management API, `emailauthn.admin.v1`, only grow: nothing in them is removed or changed. SDKs, scripts, and integrations built against an older server keep working after an upgrade, and you do not have to upgrade your SDKs at the same time. The OpenID Connect endpoints follow their specifications and change only by adding what they allow.

## What to back up

| What                | Where                                                           | Why                                                                                                         |
| ------------------- | --------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| The database        | PostgreSQL                                                      | Everything: users and their credentials, sessions, keys, settings, OpenID Connect clients, logos, and logs. |
| The encryption keys | your `.env` or secrets manager, as `EMAILAUTHN_ENCRYPTION_KEYS` | The database's secrets cannot be read without them.                                                         |
| The rest of `.env`  | your host                                                       | Public URL, instance admins, system email, and the license. Easy to recreate, quicker to restore.           |

The server keeps nothing else: it writes no file, and every setting is a variable.

Keep the encryption keys apart from the database dump. Together they are everything; apart, a leaked dump does not expose signing keys, password hashes, authenticator secrets, or provider credentials. See [Encryption keys](emailauthn://docs/self-hosting/encryption-keys.md).

### Dump the database

```bash
docker compose exec -T postgres pg_dump -U emailauthn -Fc emailauthn > emailauthn-$(date +%F).dump
```

Run it on a schedule, copy the file off the host, and test a restore now and then. If you run PostgreSQL yourself or use a managed service, use its own backups and point-in-time recovery instead.

## Restoring

1. Start PostgreSQL with an empty `emailauthn` database, and keep the server stopped.

   ```bash
   docker compose up -d postgres
   ```

2. Load the dump.

   ```bash
   docker compose exec -T postgres pg_restore -U emailauthn -d emailauthn --no-owner < emailauthn-2026-11-09.dump
   ```

3. Put back `.env` with the **same encryption keys** the dump was made under.

4. Start the server with an image at least as new as the one that made the dump.

   ```bash
   docker compose up -d
   ```

What users notice after a restore depends on how old the dump is. Users, sessions, and API keys created after it do not exist; people who signed in since then sign in again.

## Moving to another host

Do a backup and a restore. Keep the same public URL when you can. If it changes:

- Tokens issued under the old URL stop verifying, because the URL is part of every token's issuer. Point your applications at the new issuer and JWKS URL; signed-in users sign in again.
- Every OpenID Connect client must be given the new issuer, and every social provider the new callback URL.
- A passkey works only under the domain it was registered for. Check each project's passkey domain on its **Sign-in methods** page against the new URL: see [Passkeys](emailauthn://docs/sign-in/passkeys.md).
