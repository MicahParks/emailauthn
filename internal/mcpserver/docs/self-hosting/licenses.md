# Licenses

A self-hosted instance has every feature under any license. It runs under one of two free licenses if one covers you, or under the commercial license a license key grants. You choose with an environment variable, and the dashboard shows the choice.

## Who needs a license

EmailAuthn's source is available under two licenses, and you may use it under whichever covers you:

- **[Hypoxia Community License 1.0.0](https://github.com/MicahParks/emailauthn/blob/main/LICENSES/LicenseRef-Hypoxia-Community-1.0.0.md)**: any noncommercial purpose, such as personal use with no anticipated commercial application (a hobby project, study, or research), and use by a charity, school, public research organization, public safety or health organization, environmental protection organization, or government institution of any size. It also covers use for the benefit of a company with fewer than 100 individuals working as employees and independent contractors, and less than 1,000,000 USD (2019) in total revenue in the prior tax year, adjusted for inflation by the US consumer price index. A company counts every organization it controls, is controlled by, or shares control with. You may change EmailAuthn, but not give copies to others, or provide others any product that competes with it: one marketed as a substitute for EmailAuthn, even for free.
- **[PolyForm Free Trial 1.0.0](https://polyformproject.org/licenses/free-trial/1.0.0)**: evaluating whether EmailAuthn suits a particular application, for less than 32 consecutive calendar days, without giving copies to others.

Anyone neither covers buys a license key. The license texts govern: the repository's `LICENSE.md` and `LICENSES/` have them, and the dashboard shows each one in full.

### The APIs' schemas and the SDKs

The schemas of both APIs are licensed under the [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0) instead: `proto/emailauthn/v1/`, the product API's, and `proto/emailauthn/admin/v1/`, the management API's. So are `clients/`, which generates the SDKs, the SDKs themselves, the OpenAPI document an instance serves, and code you generate from these schemas. Your application can use an SDK, or a client you generate, under Apache-2.0; the instance it calls is licensed as on the rest of this page.

### Builds

The Docker image and the Linux binaries of each [release](https://github.com/MicahParks/emailauthn/releases) come only under the [Hypoxia Builds License 1.0.0](https://github.com/MicahParks/emailauthn/blob/main/LICENSES/LicenseRef-Hypoxia-Builds-1.0.0.md), on top of the license you use. You may install, run, and copy them for anything your license permits, and give unchanged copies to anyone it lets you give copies to. You may not change a build or take any part out of one: to change EmailAuthn, change its source code and build it yourself, with your own Font Awesome Pro and Web Awesome Pro subscriptions.

## Choose a license

The license is a setting like any other: an environment variable, read when the server starts. A free license is one line:

```dotenv
EMAILAUTHN_LICENSE_FREE=community
```

The values are `community` and `free-trial`. To change the license, change the variable and restart the server. An instance that sends email does not start until it has a free license or a license key; [local mode](emailauthn://docs/self-hosting/quickstart.md#local-mode) runs without one, so that trying EmailAuthn asks nothing of you first.

A badge at the top of every dashboard page names the free license: "Community" or "Free Trial until Dec 19". It opens the license's summary and full text, and says which variable sets it. In local mode with no license set it reads "Local mode: no license set". It then opens both free licenses, and says that the instance needs a license once it leaves local mode and which variables choose one. The dashboard does not change the license. A key that covers the version you run removes the badge.

### Free Trial

Free Trial covers 31 calendar days from the day you start evaluating, counted in UTC: started on November 19, it covers through December 19. Set the start beside the license, and leave it as it is for as long as you use Free Trial:

```dotenv
EMAILAUTHN_LICENSE_FREE=free-trial
EMAILAUTHN_LICENSE_TRIAL_START=2026-11-19
```

The server does not start with `free-trial` and no start date. When Free Trial ends, nothing stops: the badge reads "Free Trial ended", and the server logs a warning at each start until you set another license.

## Buy a license key

A license key costs $500 at [emailauthn.com/buy](https://emailauthn.com/buy) and grants the [Hypoxia Commercial License 1.0.0](https://github.com/MicahParks/emailauthn/blob/main/LICENSES/LicenseRef-Hypoxia-Commercial-1.0.0.md). It names a **licensee**: the organization or person it is for. In short, and the license text governs:

- **Forever, with a year of updates.** The license never expires. It covers every version of EmailAuthn released before the key's **update end date**, one year after purchase.
- **Every instance the licensee runs**: production, staging, and each replica. There are no seats.
- **Your own purposes.** You may use EmailAuthn and change its source code, including as the sign-in for your own product: your users signing in to it is your use. The builds emailauthn.com provides stay unchanged, under the Builds License above.
- **Not for others.** You may not give or sell a copy to anyone the license does not cover, host EmailAuthn for another organization, resell it or offer it as a service, or use it to build a product that competes with it.
- **Who it covers.** A key naming an organization covers the legal entity it names, with its employees and contractors, but not its parent, subsidiaries, or sister companies. A key naming a person covers that person alone.
- **Transfer.** Only with the business: to a successor that takes over all or most of it, or the part that uses EmailAuthn.
- **Payment.** The license exists only if the price was paid and not refunded or reversed. If the payment fails, or is refunded or reversed, there is no license, even though the key still verifies.

### Renewing

A renewal is a new key, also $500, whose updates end one year after it is bought. Set it as below; it replaces the old one.

Without a renewal, the versions you have stay licensed forever. A version released on or after your update end date shows the badge "Updates ended Nov 19, 2027": a reminder to renew, or to run a version released before that date. Nothing stops.

## The license key

A license key is one line of text:

```text
EMAILAUTHN-1.<payload>.<signature>
```

The payload names the license's ID, the licensee, the time it was issued, and the update end date. The signature is Ed25519. A key without an update end date is not valid.

## Install it

Set the key, and restart the server:

```dotenv
EMAILAUTHN_LICENSE_KEY=EMAILAUTHN-1.<payload>.<signature>
```

A key wins over a free license, so you can leave `EMAILAUTHN_LICENSE_FREE` set or remove it. The key is a secret setting: `EMAILAUTHN_LICENSE_KEY_FILE` reads it from a file instead.

A key that does not verify stops the server at start, with a message naming the variable: a mistyped key is caught on the day it is installed. `docker compose run --rm emailauthn check` verifies the key without starting the server.

Once installed, the badge is gone, and the **License** section of the dashboard's **Instance** page shows the licensee, the update end date, the issue date, and the license ID.

## Offline verification

EmailAuthn signs each key, and every build of the server carries the public key that verifies it, the date that version was released, and the list of [revoked keys](#revoked-keys). The check happens inside your server:

- No request is made to emailauthn.com, when the server starts or afterwards.
- No setting changes which public key is trusted.
- An [air-gapped](emailauthn://docs/self-hosting/air-gapped.md) instance is licensed the same way as any other.

## Revoked keys

emailauthn.com revokes a key whose payment failed or was reversed, such as a bank debit that did not clear, a refund, or a lost dispute. Each later version of EmailAuthn carries the list of revoked keys, so the server never has to ask emailauthn.com. On a version that knows the key was revoked, the badge reads "License key revoked" and the server logs a warning at each start, unless `EMAILAUTHN_LICENSE_FREE` is also set, which then applies; the dashboard, the API, the hosted sign-in page, and the OpenID Connect endpoints keep answering, so an upgrade never takes an instance down over its license. Versions released before the revocation still accept the key, but the license is gone all the same: the license text's Payment clause says so.

## Several replicas

Each replica reads its own variables when it starts. Give every replica the same license variables.

## In the log

```bash
docker compose logs emailauthn | grep -i licens
```

| When                                                      | Level | Message                                                                                                                         | Attributes                               |
| --------------------------------------------------------- | ----- | ------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------- |
| Start, with a key that covers this version                | info  | `licensed`                                                                                                                      | `licensee`                               |
| Start, with a free license                                | info  | `free license`                                                                                                                  | `license`, and `trialEnd` for Free Trial |
| Start in local mode, with none                            | info  | `no license set, which local mode allows: an instance that sends email needs EMAILAUTHN_LICENSE_FREE or EMAILAUTHN_LICENSE_KEY` |                                          |
| Start, after Free Trial ended                             | warn  | `Free Trial has ended: set another license`                                                                                     | `trialEnd`                               |
| Start, with a key whose updates ended before this version | warn  | `this build was released after the license key's updates ended: renew, or run an earlier version`                               | `updateEnd`                              |
| Start, when the key was revoked                           | warn  | `the license key was revoked: set another license`                                                                              | `licensee`, `id`                         |

A key that does not verify is not in this table: the server does not start, and says so on one line.
