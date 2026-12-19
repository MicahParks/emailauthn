# Security log

Every sign-in, credential change, and configuration change on an instance writes one security event. The events form one log for the whole instance: the dashboard's **Security** page, the management API, webhooks, exports, and the stdout stream all read the same rows. An event is written in the same database transaction as the change it records, so a change that commits is always logged and a change that rolls back never is.

## What an event holds

The fields below are named as JSON carries them: the management API, webhook bodies, JSON lines exports, and the stdout stream. The CSV export has one column for each, named in the second column.

| Field                    | CSV column                                                    | Holds                                                                                                                                                                                                                                                                                        |
| ------------------------ | ------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `name`                   | `id`                                                          | `events/{event}`. The ID is a UUIDv7, so IDs sort by time. It is the same on every webhook retry.                                                                                                                                                                                            |
| `type`                   | `type`                                                        | What happened, such as `sign_in.succeeded`. JSON carries the enum name, `EVENT_TYPE_SIGN_IN_SUCCEEDED`; CSV and the webhook's `EmailAuthn-Event` header carry the dotted name.                                                                                                               |
| `createTime`             | `created_at`                                                  | When the event was written, in UTC.                                                                                                                                                                                                                                                          |
| `project`                | `project_id`                                                  | `projects/{project}`, or empty for an [instance event](#project-and-instance).                                                                                                                                                                                                               |
| `outcome`                | `outcome`                                                     | Success or failure.                                                                                                                                                                                                                                                                          |
| `reason`                 | `reason`                                                      | For a failure, its [error reason](emailauthn://docs/reference/errors.md#reasons) without the prefix, in lowercase: `code_incorrect`, `rate_limited`.                                                                                                                               |
| `source`                 | `source`                                                      | The surface the action came through. See [sources](#sources).                                                                                                                                                                                                                                |
| `actor`                  | `actor_kind`, `actor_id`, `actor_label`, `agent`              | Who acted: a kind, an ID, a label captured as text, and the MCP client's name when an agent acted. See [actors](#actors).                                                                                                                                                                    |
| `target`                 | `target_type`, `target_id`, `target_label`, `target_resource` | What was acted on, such as a `user`, `session`, `api_key`, or `oidc_client`: its ID, a label captured as text, and its resource name.                                                                                                                                                        |
| `email`                  | `email`                                                       | The address the event concerns.                                                                                                                                                                                                                                                              |
| `endUser`                | `user_id`                                                     | The user the event concerns, as `projects/{project}/users/{user}`.                                                                                                                                                                                                                           |
|                          | `session_id`, `flow_id`                                       | The session and the sign-in flow the event concerns. Only the CSV export carries these two.                                                                                                                                                                                                  |
| `oidcClientId`           | `oidc_client_id`                                              | The OpenID Connect client, on the provider's events and on changes to a client.                                                                                                                                                                                                              |
| `ipAddress`, `userAgent` | `ip_address`, `user_agent`                                    | Where the action came from. See [what a secret-key call records](#what-a-secret-key-call-records).                                                                                                                                                                                           |
| `requestId`              | `request_id`                                                  | The ID of the request that wrote the event: the `X-Request-Id` response header of the call, also in the `request_id` metadata of an error's `ErrorInfo` and on every server log line of the request. Empty on events no request wrote, such as a delivery report or a start of the instance. |
| `detail`                 | `detail`                                                      | A JSON object whose fields depend on the type, at most 8 KiB. [Event types](#event-types) lists the notable ones.                                                                                                                                                                            |

A webhook body also carries `user`, the user's record when the event was written, and `session` on session events. [Events](emailauthn://docs/reference/events.md#event) in the API reference lists the message field by field.

## Project and instance

Every event belongs to one project or to the instance.

- **A project's events** are everything its users do and everything done to it: sign-ins, credentials, sessions, groups, its OpenID Connect provider, its email, and every change to its settings, keys, members, and webhooks, whoever made the change.
- **The instance's events** are the dashboard's own and the server's: accounts signing in to the dashboard and changing their credentials, accounts created, changed, and deleted, personal access tokens created and revoked, agents connected to and disconnected from the [MCP server](emailauthn://docs/manage/mcp.md), exports of the instance's log or of every project's log at once, an instance admin opening one of the dashboard's own emails, an encryption key forgotten, and each start of the server with any change of its settings or license.

An instance event has an empty `project`. Its `endUser`, when it has one, names the account's user in the dashboard's own project.

## Actors and sources

### Actors

The actor is captured when the event is written, so it still reads after the key, token, account, or user is gone. JSON carries the kind as an enum name, such as `EVENT_ACTOR_KIND_API_KEY`; CSV carries the short name below.

| Kind              | Who acted                                                                                                                                                           | Label                                                                   |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `user`            | An end user, with their own access token, or signing in on the hosted page once they are known.                                                                     | Their address.                                                          |
| `account`         | A dashboard member, in the dashboard or through an agent on the [MCP server](emailauthn://docs/manage/mcp.md).                                            | Their address. `agent` names the MCP client when an agent acted.        |
| `api_key`         | A secret or publishable key on the product API.                                                                                                                     | The key's name and prefix: `Storefront (ea_pk_abcd…)`.                  |
| `personal_token`  | A personal access token on the management API.                                                                                                                      | Its owner, name, and prefix: `owner@example.com via ci (ea_pat_AbC1…)`. |
| `bootstrap_token` | The [bootstrap token](emailauthn://docs/self-hosting/bootstrap-token.md).                                                                                 | `bootstrap`. It has no ID.                                              |
| `system`          | The instance itself: a delivery report from the email provider, a start of the server, or an account's instance admin role matched to `EMAILAUTHN_ADMINS` at start. | Empty.                                                                  |
| `anonymous`       | No one identified yet, such as a failed sign-in for an unknown address or a refused request at the OpenID Connect endpoints.                                        | Empty.                                                                  |

### Sources

| Source      | The action came through                                                                                                         | IP address and user agent                                                                                                         |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `api`       | The product API.                                                                                                                | For a publishable key or a user's access token, the connection's. For a secret key, see [below](#what-a-secret-key-call-records). |
| `hosted`    | The hosted sign-in page of the [OpenID Connect provider](emailauthn://docs/integrate/openid-connect.md).              | The browser's.                                                                                                                    |
| `oidc`      | The OpenID Connect endpoints: authorize, token, logout, and the rest.                                                           | The caller's.                                                                                                                     |
| `dashboard` | The dashboard, its own sign-in included.                                                                                        | The member's browser.                                                                                                             |
| `mcp`       | An agent on the MCP server, acting as a member.                                                                                 | The agent's connection.                                                                                                           |
| `admin_api` | The [management API](emailauthn://docs/manage/management-api.md) with a personal access token or the bootstrap token. | The caller's.                                                                                                                     |
| `system`    | The instance itself.                                                                                                            | None.                                                                                                                             |

The connection's address is the client's address as the instance sees it. Behind a proxy, set `EMAILAUTHN_CLIENT_IP_HEADER` so it is not the proxy's; see [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md).

### What a secret-key call records

A backend that calls with a secret key acts for a user who is somewhere else. On `CreateFlow`, `AdvanceFlow`, `VerifyEmailLink`, `RefreshSession`, `RevokeSession`, and `RevokeUserSessions` it can send that user's `endUserIpAddress` and `endUserAgent`.

- When the call sends either one, the event records what was sent, and never the backend's own address or agent.
- When it sends neither, the event records no IP address and no user agent, as every other secret-key call does: the backend's own would say nothing about the user.
- `endUserIpAddress` may be an address or an address and port, such as Go's `r.RemoteAddr`; the port is dropped.
- `sign_in.succeeded` records the address and agent the flow was started with, whichever request completes it.

Forward both on every call you make for a user. The [per-IP limits](emailauthn://docs/security/abuse-protection.md#failed-attempts-per-ip-address) and [new-device notices](emailauthn://docs/security/notices.md#new-device-notices) read the same values, so a backend that forwards no address gets no per-IP limit, and one that forwards no agent is one device for all of its users.

## What is never logged

- **No secret, code, token, or password.** `detail` holds names, counts, and settings, never a credential. API keys and personal access tokens are named by their prefix.
- **No query string of a webhook URL.** A webhook endpoint's events label it by scheme, host, and path, because a query string may hold a token.
- **No secret setting.** `abuse_rules.updated`, `email_provider.updated`, and `social_provider.updated` name the fields that changed, never a secret's value. `sign_in_policy.updated` records each changed field with its new value; none of them is a secret.

What the log does keep about people: email addresses, IP addresses, user agents, and in a few types an address inside `detail`, such as the previous address of `user.primary_email_changed`. `user.deleted` keeps the address of the user it deleted.

### Redacting a deleted user

To delete a user and take their addresses out of the log, choose **Delete user** on their page in the dashboard and check **Also redact them in the security log**. Through the API, call `UserService.DeleteUser` or the management API's `ProjectUserService.DeleteProjectUser` with `redactEvents` set to `true`.

In the same transaction as the deletion, every event of the project about the user, or naming an address they had when deleted, is rewritten: each address in it, as `email`, the actor, or the target, becomes `[redacted]`, one they had replaced or removed before included; `detail` becomes `{}`, so the previous address in a `user.primary_email_changed` goes too; and the IP address and user agent are cleared, unless a dashboard account or a token of the management API acted, since those are the administrator's, not the user's. A `user.events_redacted` event records how many events were rewritten. The events stay, so the project's history still reads. A webhook delivery still waiting sends the rewritten event, without the `user` and `session` records.

Redaction does not change:

- An event that names an address the user had already replaced or removed and does not say it was them, such as a sign-in started with that address: it may be another user's now.
- Events already delivered to a webhook, written to stdout, or exported.

## Rows outlive their subjects

An event refers to nothing by foreign key, and its labels are captured as text. Deleting a user, an API key, a member, an account, or a whole project leaves its events in place, still labeled as they were. Deleting a user deletes their addresses, credentials, sessions, and emails, and keeps their events.

A deleted project's events stay until they age out. Only instance admins and the bootstrap token can still read them, in the list of every project's events.

## The Security page

The project's **Security** page, under **Data** in the sidebar, lists the project's events, newest first. Every member of the project can read it, viewers included.

- **Event**, **Outcome**, **Address**, and **Time** filter the list. **Address** matches one exact address.

- **More filters** narrows by the kind of actor, an actor's ID, a user's ID, an IP address, a request ID, and the source.

- Open an event to see all of its fields.

- **Export** downloads the events the filters select as **CSV** or **JSON lines**. See [Export and stream events](emailauthn://docs/security/export-and-streaming.md).

A user's own page shows their **Recent events**.

Instance admins also have **Instance** > **Security**. **Dashboard** lists the instance's own events: the dashboard's and the server's. **Projects** lists the events of every project in one list, deleted projects included.

## Reading through the management API

`emailauthn.admin.v1.SecurityEventService` reads the same log. Call it with a personal access token from the account page's **Access tokens**, or with the bootstrap token.

| Method                 | Does                                                                                                                                     |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `ListSecurityEvents`   | Lists events newest first, 100 a page by default and at most 500.                                                                        |
| `GetSecurityEvent`     | Returns one event by its name, `events/{event}`.                                                                                         |
| `ExportSecurityEvents` | Returns pages of CSV or JSON lines. See [Export and stream events](emailauthn://docs/security/export-and-streaming.md#export). |
| `ListEventTypes`       | Returns every event type the instance writes, each enum name with its dotted name. Any caller may call it.                               |

The `parent` decides which events, and who may read them:

| `parent`             | Events                                                       | Who may read                                                                                                   |
| -------------------- | ------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------- |
| `projects/{project}` | That project's.                                              | Every member of the project, viewers included, instance admins, and the bootstrap token.                       |
| `projects/-`         | Every project's. Deleted projects' too, for instance admins. | Instance admins and the bootstrap token see every project; anyone else sees the projects they are a member of. |
| `instance`           | The instance's own.                                          | Instance admins and the bootstrap token.                                                                       |

A project you are not a member of answers `NOT_FOUND`, and so does `GetSecurityEvent` for an event you could not list. `instance` answers `PERMISSION_DENIED` to anyone but an instance admin or the bootstrap token. A read-only token can list, get, and export.

With `TOKEN` set to a personal access token, this lists a project's failed and locked sign-ins since December 1:

```bash
curl https://auth.example.com/api/emailauthn.admin.v1.SecurityEventService/ListSecurityEvents \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{
    "parent": "projects/01a1be04-5890-7fe1-9d57-c81c4dada859",
    "filter": {
      "types": ["EVENT_TYPE_SIGN_IN_FAILED", "EVENT_TYPE_SIGN_IN_LOCKED"],
      "startTime": "2026-12-01T00:00:00Z"
    }
  }'
```

The response holds `events` and a `nextPageToken`; send it as `pageToken` for the next page. Every filter field narrows, and an unset one matches everything:

| Filter field           | Matches                                                 |
| ---------------------- | ------------------------------------------------------- |
| `types`                | Any of these types, as enum names.                      |
| `outcome`              | `EVENT_OUTCOME_SUCCESS` or `EVENT_OUTCOME_FAILURE`.     |
| `actorKind`, `actorId` | The kind of actor, and one actor's UUID.                |
| `endUser`              | One user, as `projects/{project}/users/{user}`.         |
| `email`                | One exact address.                                      |
| `ipAddress`            | One IP address.                                         |
| `requestId`            | One request ID.                                         |
| `startTime`, `endTime` | A time range: `startTime` included, `endTime` excluded. |
| `sources`              | Any of these sources, such as `EVENT_SOURCE_ADMIN_API`. |

A malformed value, such as an `email` that is not an address, answers `INVALID_ARGUMENT`.

## Webhooks

A project's [webhook endpoints](emailauthn://docs/integrate/webhooks.md) receive the project's events of the types each one subscribes to. The [instance webhook](emailauthn://docs/security/export-and-streaming.md#the-instance-webhook) receives every event of every project and of the instance. Both post the same `Event` body, signed the same way.

## Retention

Events are kept for 365 days by default, and `EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS` sets it from 30 to 36500 days for the whole instance. Older events are deleted. To keep them longer, export them or stream them to your own systems; see [Retention](emailauthn://docs/security/export-and-streaming.md#retention).

## Event types

A type is `{resource}.{verb}`. `detail` keys are listed only where a type has them.

### Sign-in

| Type                | Written when                                                                                                                                                                                                                                                                                            | Notable `detail`                                                                                                                                           |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `sign_in.succeeded` | A sign-in, password reset, or reauthentication flow completed.                                                                                                                                                                                                                                          | `intent`, `factors`, `amr`, `aal`, `user_created`, `new_device`; `provider` for social sign-in.                                                            |
| `sign_in.failed`    | A proof was refused: a wrong code, password, TOTP code, recovery code, or passkey, a refused social sign-in, or a magic link denied in another browser. `reason` says why.                                                                                                                              | `factor`, `intent`; `provider` for social; `reason` `link_denied` for a denied link.                                                                       |
| `sign_in.blocked`   | An [abuse rule](emailauthn://docs/security/abuse-protection.md) refused a sign-in email, a CAPTCHA was missing or refused at the password step, or an IP address had made too many failed attempts. `reason` is `email_not_allowed`, `captcha_required`, `captcha_failed`, or `rate_limited`. | `factor`, the step refused: `email` for an email the rules refused, or the proof refused: `email_code`, `password`, `totp`, `recovery_code`, or `passkey`. |
| `sign_in.locked`    | Wrong guesses locked one method for one address or user. `reason` is `too_many_attempts`.                                                                                                                                                                                                               | `factor`, `failures`, `locked_until` (empty at the hard limit).                                                                                            |

### Email

| Type                 | Written when                                                                                                           | Notable `detail`                                  |
| -------------------- | ---------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------- |
| `challenge.created`  | A flow created a sign-in email: sent, captured, returned to a secret key, or held back for a flow that cannot sign in. | `preset`, `purpose`.                              |
| `challenge.verified` | An email's code or link was proved.                                                                                    | `by` (`code` or `link`), `time_to_verify_ms`.     |
| `challenge.failed`   | An email's last allowed attempt was spent.                                                                             |                                                   |
| `email.sent`         | The email provider accepted an email, or the project captured it because it has no provider.                           | `status` (`sent` or `captured`).                  |
| `email.failed`       | The email provider refused an email.                                                                                   | `status`, and `detail` with the provider's words. |
| `email.delivered`    | The provider reported delivery. Actor and source are `system`.                                                         | `status`, `detail`.                               |
| `email.bounced`      | The provider reported a bounce. A permanent bounce also suppresses the address.                                        | `status`, `detail`.                               |
| `email.complained`   | The recipient marked the email as spam. The address is suppressed.                                                     | `status`, `detail`.                               |

### Users and addresses

| Type                         | Written when                                                                          | Notable `detail`                                       |
| ---------------------------- | ------------------------------------------------------------------------------------- | ------------------------------------------------------ |
| `user.created`               | A user was created.                                                                   | `source`: `sign_in`, `api`, `import`, or `social`.     |
| `user.updated`               | A user's fields changed, or an admin's credential reset cleared their recovery codes. | `fields`.                                              |
| `user.deleted`               | A user was deleted. The event keeps their address.                                    |                                                        |
| `user.blocked`               | A user was blocked.                                                                   |                                                        |
| `user.unblocked`             | A user was unblocked.                                                                 |                                                        |
| `user.events_redacted`       | A deleted user's addresses were [redacted](#redacting-a-deleted-user) from the log.   | `events`, the count.                                   |
| `user.email_added`           | An address was added to a user, beside the others or in the primary's place.          | `source`: `self`, `api`, `import`, or `social`.        |
| `user.email_verified`        | A user proved an address.                                                             |                                                        |
| `user.email_removed`         | An address was removed.                                                               | `reason` `replaced` when a new address took its place. |
| `user.primary_email_changed` | Another address became the user's primary.                                            | `previous`, the old primary address.                   |

### Credentials

A new password refused because it appears in a known breach writes a failure of the type it would have written, `password.set`, `password.changed`, or `password.reset`, with `reason` `password_breached`.

A password event's `cause` says who set it: `user` is the user, `secret_key` your backend with a secret key, `admin` a project member resetting it in the dashboard or the management API, and `import` a password hash brought from another system.

| Type                           | Written when                                                                                                                                                                                             | Notable `detail`                                                                                                   |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| `password.set`                 | A password was set where there was none: at sign-up, by a secret key, by an admin, or by an import.                                                                                                      | `cause`, as for `password.changed`, `algorithm`, `change_required`.                                                |
| `password.changed`             | A password replaced another: by the user, by a secret key or an admin, or at sign-in because a change was required or the old one was found breached.                                                    | `cause` (`user`, `secret_key`, `admin`, `import`, `required`, `breached`), `algorithm`, `change_required`.         |
| `password.reset`               | A password reset flow set a new password. Every session of the user was revoked.                                                                                                                         | `cause`, `algorithm`.                                                                                              |
| `password.removed`             | A user's password was removed.                                                                                                                                                                           | `forced`. `cause` `address_proven` when the first emailed proof of an address removed it.                          |
| `password.change_required`     | A secret key or an admin required the user to change their password at the next sign-in. A password found breached at sign-in writes no event of its own; the change that follows is `password.changed`. | `cause` `required`.                                                                                                |
| `mfa.totp_enrolled`            | An authenticator app was confirmed.                                                                                                                                                                      | `replaced`, true for a new phone.                                                                                  |
| `mfa.totp_removed`             | An authenticator app was removed.                                                                                                                                                                        | `recovery_codes_deleted`. `cause` `address_proven` when the first emailed proof of an address removed it.          |
| `mfa.recovery_codes_generated` | Recovery codes were issued: the first ten with an authenticator app, or a new set.                                                                                                                       | `count`.                                                                                                           |
| `mfa.recovery_code_used`       | A recovery code passed a second factor.                                                                                                                                                                  | `remaining`.                                                                                                       |
| `mfa.recovery_codes_removed`   | An admin's credential reset, or the first emailed proof of an address, deleted a user's recovery codes on their own.                                                                                     | `count`. `cause` `address_proven` when the first emailed proof of an address removed it.                           |
| `passkey.registered`           | A passkey was added.                                                                                                                                                                                     | `backup_eligible`, `user_verified`, `aaguid`.                                                                      |
| `passkey.removed`              | A passkey was removed.                                                                                                                                                                                   | `force`, `recovery_codes_deleted`. `cause` `address_proven` when the first emailed proof of an address removed it. |
| `passkey.sign_count_regressed` | A passkey presented a signature counter no higher than the one stored: it may have been cloned.                                                                                                          | `stored`, `presented`.                                                                                             |
| `social.linked`                | An account at a social provider was linked to a user.                                                                                                                                                    | `provider`, `auto` (linked by address without asking).                                                             |
| `social.unlinked`              | A social account was unlinked.                                                                                                                                                                           | `provider`, `force`. `cause` `address_proven` when the first emailed proof of an address removed it.               |

### Sessions

| Type                      | Written when                                                                                                                        | Notable `detail`                                                                                                                                        |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `session.created`         | A session was created by a flow or by the OpenID Connect token endpoint.                                                            | `kind` (`api`, `oidc`, or `dashboard`), `amr`, `aal`.                                                                                                   |
| `session.revoked`         | One session, or all of a user's sessions, was revoked.                                                                              | `cause`, a session's `revokeCause` in lowercase or `address_proven`; `count` and `browser_sessions` when all of a user's sessions were revoked at once. |
| `session.reuse_detected`  | A spent refresh token was presented, and the session was revoked. See [Sessions](emailauthn://docs/concepts/sessions.md). |                                                                                                                                                         |
| `session.reauthenticated` | A user proved themselves again on an existing session: a step-up, or an authenticator app confirmed with their own access token.    | `amr`, `aal`.                                                                                                                                           |

### Groups

| Type                   | Written when                     | Notable `detail`               |
| ---------------------- | -------------------------------- | ------------------------------ |
| `group.created`        | A group was created.             |                                |
| `group.updated`        | A group's fields changed.        | `fields`.                      |
| `group.deleted`        | A group was deleted.             |                                |
| `group.member_added`   | Users were added to a group.     | `users`, their resource names. |
| `group.member_removed` | Users were removed from a group. | `users`.                       |

### OpenID Connect

| Type                    | Written when                                                                                                                                                                                                                       | Notable `detail`                       |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------- |
| `oidc.authorize_failed` | An authorization request for a known client was refused, such as a redirect URI that is not registered, or `prompt=none` with no signed-in browser or from a client that must ask first. Nothing is written for an unknown client. |                                        |
| `oidc.token_failed`     | A token, revocation, or introspection request from a known client was refused.                                                                                                                                                     | `error`, `endpoint`, `grant_type`.     |
| `oidc.access_denied`    | A user outside a client's allowed groups was refused a code or a refresh.                                                                                                                                                          |                                        |
| `oidc.logout`           | A logout ended browser sessions.                                                                                                                                                                                                   | `via`, `browser_sessions`, `sessions`. |

### Project configuration

These are written the same way whether the change came from the dashboard, an agent, or the management API; the actor and source say which.

| Type                              | Written when                                                                                                                                                                                                                   | Notable `detail`                                                                                                                                                       |
| --------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `project.created`                 | A project was created.                                                                                                                                                                                                         | `fields`, the settings it was created with.                                                                                                                            |
| `project.updated`                 | A project's settings changed.                                                                                                                                                                                                  | `fields`.                                                                                                                                                              |
| `project.deleted`                 | A project was deleted.                                                                                                                                                                                                         |                                                                                                                                                                        |
| `member.added`                    | An existing account was added to the project. Accepting an invitation writes `invitation.accepted` instead.                                                                                                                    | `role`.                                                                                                                                                                |
| `member.updated`                  | A member's role changed.                                                                                                                                                                                                       | `from`, `role`.                                                                                                                                                        |
| `member.removed`                  | A member was removed, or left.                                                                                                                                                                                                 | `role`, `left`.                                                                                                                                                        |
| `invitation.created`              | Someone was invited to the project.                                                                                                                                                                                            | `role`.                                                                                                                                                                |
| `invitation.deleted`              | An invitation was revoked, declined by the invitee, or replaced when the address was added as a member.                                                                                                                        | `cause` (`revoked`, `declined`, or `member_added`).                                                                                                                    |
| `invitation.accepted`             | An invitation was accepted, and the invitee became a member.                                                                                                                                                                   | `role`.                                                                                                                                                                |
| `api_key.created`                 | An API key was created.                                                                                                                                                                                                        | `kind`, `prefix`.                                                                                                                                                      |
| `api_key.updated`                 | An API key was renamed.                                                                                                                                                                                                        | `fields`, `prefix`.                                                                                                                                                    |
| `api_key.revoked`                 | An API key was revoked.                                                                                                                                                                                                        | `kind`, `prefix`.                                                                                                                                                      |
| `email_provider.updated`          | The email provider was connected or changed, or its webhook URL rotated.                                                                                                                                                       | `kind`, `from_address`; `fields` for a change that named its fields; `change` `webhook_token_rotated` for a rotation.                                                  |
| `email_provider.deleted`          | The email provider was removed.                                                                                                                                                                                                |                                                                                                                                                                        |
| `email_provider.tested`           | A test email was sent, `email` its recipient, or the sending domain's DNS was checked.                                                                                                                                         | `test`: `email` or `domain`; `kind`; `domain` for a domain check.                                                                                                      |
| `branding.updated`                | Branding, a logo, or an email's copy changed.                                                                                                                                                                                  | `fields`; `logo` and `change` for a logo; `locale`, `purpose`, and `change` for copy; `change` is `reset` and `logos_removed` when branding was reset to the defaults. |
| `sign_in_policy.updated`          | The [sign-in policy](emailauthn://docs/sign-in/policy.md) changed, or was reset to the defaults.                                                                                                                     | Each changed field with its new value; `change` is `reset` for a reset.                                                                                                |
| `abuse_rules.updated`             | The [abuse rules](emailauthn://docs/security/abuse-protection.md) changed, or were reset to the defaults.                                                                                                            | `fields`; for a reset, only `change`: `reset`.                                                                                                                         |
| `social_provider.created`         | A social provider was added.                                                                                                                                                                                                   | `kind`.                                                                                                                                                                |
| `social_provider.updated`         | A social provider changed.                                                                                                                                                                                                     | `fields`.                                                                                                                                                              |
| `social_provider.deleted`         | A social provider was deleted.                                                                                                                                                                                                 | `deleted_identity_count`.                                                                                                                                              |
| `oidc_client.created`             | An OpenID Connect client was created.                                                                                                                                                                                          | `kind`.                                                                                                                                                                |
| `oidc_client.updated`             | A client changed.                                                                                                                                                                                                              | `fields`, or `logo`.                                                                                                                                                   |
| `oidc_client.deleted`             | A client was deleted.                                                                                                                                                                                                          | `kind`.                                                                                                                                                                |
| `oidc_client.secret_created`      | A client secret was created.                                                                                                                                                                                                   | `secret`, the new secret's ID.                                                                                                                                         |
| `oidc_client.secret_deleted`      | A client secret was deleted.                                                                                                                                                                                                   | `secret`.                                                                                                                                                              |
| `webhook_endpoint.created`        | A webhook endpoint was added.                                                                                                                                                                                                  |                                                                                                                                                                        |
| `webhook_endpoint.updated`        | A webhook endpoint changed, or one of its deliveries was retried.                                                                                                                                                              | `fields`; for a retry, `change`: `delivery_retried` and `delivery`.                                                                                                    |
| `webhook_endpoint.deleted`        | A webhook endpoint was deleted.                                                                                                                                                                                                |                                                                                                                                                                        |
| `webhook_endpoint.secret_rotated` | A webhook endpoint's signing secret was replaced.                                                                                                                                                                              |                                                                                                                                                                        |
| `signing_key.rotated`             | A new signing key was published.                                                                                                                                                                                               | `algorithm`.                                                                                                                                                           |
| `suppression.created`             | An address was added to the suppression list, by hand or by a permanent bounce or a complaint the provider reported; for a report, actor and source are `system`, and a report for an address already on the list writes none. | `reason`: `bounce` or `complaint` for a report.                                                                                                                        |
| `suppression.deleted`             | An address was taken off the suppression list.                                                                                                                                                                                 |                                                                                                                                                                        |

### Data access

Reading data that could expose users is logged too.

| Type                       | Written when                                                                                                                               | Notable `detail`    |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ | ------------------- |
| `users.exported`           | A project's users were exported. The management API writes one for each page.                                                              | `format`, `rows`.   |
| `email_message.viewed`     | A developer or above opened a stored email, its code and link included. A viewer sees the email without them, and nothing is written.      |                     |
| `security_events.exported` | An export of this log started. It is written once, on the first page, in the project for a project's export and in the instance otherwise. | `format`, `parent`. |

### Instance

| Type                       | Written when                                                                                                                                                            | Notable `detail`                                                                                            |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| `account.created`          | A dashboard account signed in for the first time.                                                                                                                       | `instance_admin`.                                                                                           |
| `account.updated`          | An account changed its display name, or a start of the server gave or took its instance admin role to match `EMAILAUTHN_ADMINS`.                                        | `fields`; `instance_admin`, the new value, for a role change.                                               |
| `account.deleted`          | A dashboard account was deleted, by an instance admin through the management API or by itself in the dashboard.                                                         |                                                                                                             |
| `personal_token.created`   | A personal access token was created.                                                                                                                                    | `prefix`, `read_only`.                                                                                      |
| `personal_token.revoked`   | A personal access token was revoked.                                                                                                                                    | `prefix`.                                                                                                   |
| `mcp_connection.approved`  | An account let an agent connect to the MCP server. The target is the agent, by name.                                                                                    | `client_id`, `scope`.                                                                                       |
| `mcp_connection.deleted`   | An account disconnected an agent.                                                                                                                                       |                                                                                                             |
| `instance.started`         | A server process started. Actor and source are `system`.                                                                                                                | `version`; `previous_version` when the last start ran another.                                              |
| `instance.config_changed`  | A server started with settings that differ from the last start's. The server compares a keyed hash of each variable, so it names what changed and never stores a value. | `variables`, the names that were set, unset, or changed.                                                    |
| `license.changed`          | A server started under another license than the last start: none, the Free Trial, Community, or a key.                                                                  | `license` and `previous_license`, each `none`, `free-trial`, `community`, or `key`; `license_id` for a key. |
| `encryption_key.forgotten` | `emailauthn forget-key` deleted or replaced everything sealed under an encryption key.                                                                                  | `key_id`, and a count for each kind of value it deleted or replaced.                                        |
