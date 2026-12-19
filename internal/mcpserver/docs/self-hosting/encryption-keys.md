# Encryption keys

A self-hosted instance encrypts the secrets it stores with keys you supply: signing keys, provider credentials, password hashes, authenticator secrets, and more. The database alone is not enough to read them, and it is not enough to restore them either. The server never generates a key and never writes one down: an instance that sends email does not start without `EMAILAUTHN_ENCRYPTION_KEYS`.

## What the keys protect

| Stored in the database                                                                                      | Protection             |
| ----------------------------------------------------------------------------------------------------------- | ---------------------- |
| Signing keys (the private keys that sign access tokens and ID tokens)                                       | encrypted              |
| Each session's refresh secret                                                                               | encrypted              |
| Password hashes: each argon2id hash, or an imported hash until the user's next password sign-in replaces it | hashed, then encrypted |
| Authenticator app (TOTP) secrets                                                                            | encrypted              |
| Social providers' client secrets, and Apple's private key                                                   | encrypted              |
| Email provider credentials                                                                                  | encrypted              |
| CAPTCHA secrets                                                                                             | encrypted              |
| Webhook signing secrets, the instance's security event webhook included                                     | encrypted              |
| Each connected agent's token secret (the MCP server)                                                        | encrypted              |
| The first response of a management API create sent with a `request_id`, kept 24 hours                       | encrypted              |
| A social sign-in in progress, for the sign-in's 30 minutes                                                  | encrypted              |
| One-time codes and sign-in flow tokens                                                                      | stored as a keyed hash |

Encryption is AES-256-GCM. Each value is bound to its purpose, so a value encrypted as one kind of secret cannot be decrypted as another.

API keys, personal access tokens, link tokens, recovery codes, the hosted page's single sign-on cookies, and OpenID Connect client secrets are not encrypted. They are stored as one-way hashes and cannot be recovered by anyone. The bootstrap token is not stored at all: the server holds only the digest you configure.

## The keyring

`EMAILAUTHN_ENCRYPTION_KEYS` is one key, or a comma-separated list of them.

```bash
openssl rand -base64 32
```

```dotenv
EMAILAUTHN_ENCRYPTION_KEYS=q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=
```

- A **key** is 32 random bytes, base64-encoded, as the command above prints. A value from a platform's secret generator works as long as it is 32 bytes of base64.
- Each key has an **ID**, stored beside everything the key encrypts. A key written alone gets an ID derived from the key itself, eight hexadecimal digits such as `35939753`. To choose the ID, write `id:key`, such as `2026-11:q83v…`. An ID cannot contain a colon or a comma, cannot be `local`, and must never be reused for a different key.
- The **first** key is the current one: it encrypts everything written from now on. Every key in the list can decrypt.

The server refuses to start with a key that is not 32 bytes or an ID listed twice.

[Setup](emailauthn://docs/self-hosting/quickstart.md#build-your-files-with-setup) generates a key when it builds your files, unless you give it one.

To keep the keys out of the environment, set `EMAILAUTHN_ENCRYPTION_KEYS_FILE` to the path of a file that holds the same value: see [Secrets from files](emailauthn://docs/self-hosting/configuration.md#secrets-from-files).

> **Warning:** Store the keys outside the server and outside the database backup: in a
> password manager or a secrets manager. If you lose a key, everything it
> encrypted is gone.

## Local mode's key

[Local mode](emailauthn://docs/self-hosting/quickstart.md#local-mode) starts with no key set. It then encrypts with a key built into the server, with the ID `local`. That key is the same in every copy of EmailAuthn, so it protects nothing, which is why it is only ever used in local mode.

An instance that sends email refuses to start on a database local mode encrypted, and its error names the key `local`. Start an instance you keep on a new database. To keep the database instead, stop the server and drop what local mode encrypted, with your own key set:

```bash
docker compose run --rm emailauthn forget-key local
```

[Dropping an old key](#dropping-an-old-key) says what that deletes and replaces.

## Rotating

1. Generate a new key.

2. Put it **first** in the list and keep the old keys after it, each written exactly as before, so that it keeps its ID.

   ```dotenv
   EMAILAUTHN_ENCRYPTION_KEYS=Zm9yLWRvY3Mtb25seS1ub3QtYS1yZWFsLWtleS0wMDE=,q83vEjRWeJCrze8SNFZ4kKvN7xI0VniQq83vEjRWeJA=
   ```

3. Restart the server.

When it starts, the server encrypts everything stored under an older key again with the new one, in the background, then logs which older keys nothing needs anymore, by ID. It covers every kind in the table above but the stored create responses, the social sign-ins in progress, and the keyed hashes, none of which lives longer than a day:

```json
{"level":"INFO","msg":"re-sealed values under the current encryption key","current":"631eb471","resealed":42}
{"level":"INFO","msg":"older encryption keys","unused":["35939753"],"still_used":null}
```

## Dropping an old key

1. Wait for `older encryption keys` to list the key under `unused`. It is logged at every start while the list holds more than one key.
2. Wait 30 minutes more, or your longest challenge lifetime if you raised it past that. A sign-in in progress, and the one-time code it sent, are protected by the key that was current when it started, so a sign-in started before the rotation and finished after you drop the key fails, and the user starts again. A management API create retried with the same `request_id` within 24 hours of the drop is asked for a new ID.
3. Remove the key from the list and restart.

The server refuses to start while anything is encrypted with a key that is not in the list, and its error names the key. That happens when a key is dropped before step 1, or when an older backup is restored. Put the key back in the list after the current one, restart, and drop it once it is `unused`.

If the key is lost, what it encrypted is lost with it. Tell the server to forget it, with the instance stopped:

```bash
docker compose run --rm emailauthn forget-key 35939753
```

It deletes or replaces everything the key encrypted, in one transaction, and logs each project and endpoint it touched:

- Sessions and connected agents are deleted. Users sign in again; agents connect again.
- Passwords are deleted. Their users sign in another way, such as an emailed code, and set a new password with a reset.
- Authenticator apps (TOTP) are deleted. Their users set one up again; where multi-factor authentication is required, they do so at their next sign-in.
- Social providers' secrets are cleared, which turns those providers off. Enter each secret again in the dashboard.
- Email provider credentials are deleted, and CAPTCHA is turned off where its secret was lost. Enter them again in the dashboard.
- Webhook signing secrets are replaced with new ones that nobody has seen. Rotate each endpoint's secret in the dashboard and give the new one to its receiver. The instance's security event webhook takes its secret from `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET` again at the next start.
- Signing keys are deleted, and a project whose active key was lost gets a new one at once. Tokens the old keys signed stop verifying, so signed-in users refresh or sign in again.

Then start the instance.

If a key leaks, rotate at once, wait for `unused`, and drop the leaked key.

## More than one replica

Every replica must have the same list, in the same order. Roll a new key out to all of them before any replica uses it as the current key: first add it at the end of the list everywhere, then move it to the front everywhere.
