# License

Required Notice: Copyright Hypoxia, LLC (https://emailauthn.com)

The source code in this repository, EmailAuthn's, is source-available, not open source. You may use it under
whichever of these two licenses covers you:

| License | Covers |
| --- | --- |
| [Hypoxia Community License 1.0.0](LICENSES/LicenseRef-Hypoxia-Community-1.0.0.md) | Any noncommercial purpose, including personal use with no anticipated commercial application, and use by a charity, school, public research organization, public safety or health organization, environmental protection organization, or government institution of any size. Use for the benefit of a company with fewer than 100 individuals working as employees and independent contractors, and less than 1,000,000 USD (2019) in total revenue in the prior tax year, adjusted for inflation; a company includes every organization it controls, is controlled by, or shares control with. Never distributing copies, or providing others any product that competes with EmailAuthn |
| [PolyForm Free Trial License 1.0.0](LICENSES/LicenseRef-PolyForm-Free-Trial-1.0.0.md) | Evaluating whether the software suits a particular application, for less than 32 consecutive calendar days. Never distributing copies |

SPDX: `LicenseRef-Hypoxia-Community-1.0.0 OR LicenseRef-PolyForm-Free-Trial-1.0.0`

Free Trial's text is the [PolyForm Project](https://polyformproject.org)'s, unchanged. The table summarizes both; the
texts govern.

## License keys

If neither covers you, buy a license key at [emailauthn.com](https://emailauthn.com/docs/self-hosting/licenses).
A key grants the [Hypoxia Commercial License 1.0.0](LICENSES/LicenseRef-Hypoxia-Commercial-1.0.0.md), which is
granted only with a key, so it is not in the SPDX expression. In short, and its text governs:

- The license lasts forever and covers every version released before the key's update end date, one year after
  purchase. A renewal is a new key.
- One key covers every instance its licensee runs. A key naming an organization covers that legal entity, with its
  employees and contractors.
- You may use the software and change its source code for your own purposes, including as the sign-in for your own
  product. You may not redistribute it, host it for other organizations, resell it, or build a competing product.
- A key transfers only with the business.

## Builds

The builds of EmailAuthn that Hypoxia, LLC provides, its Docker image and binaries, are not offered under the
licenses above. A build comes only under the [Hypoxia Builds License 1.0.0](LICENSES/LicenseRef-Hypoxia-Builds-1.0.0.md),
on top of the license you use the source code under:

- You may install, run, and copy a build for any purpose your license permits.
- You may give an unchanged copy, with its terms, to anyone your license lets you give copies to. Each needs a license
  of their own.
- You may not change a build, or extract any part of one. To change EmailAuthn, change its source code and build it
  yourself.

The text governs.

## The API schema and the SDKs

`proto/emailauthn/v1/`, the product API's schema, `proto/emailauthn/admin/v1/`, the management API's schema, and
`clients/`, which generates the seven SDKs, are licensed under the [Apache License 2.0](LICENSES/Apache-2.0.txt)
instead (SPDX `Apache-2.0`), as are the SDKs, the OpenAPI document an instance serves, and code generated from these
schemas. The licenses above do not apply to them.

## Third-party software

EmailAuthn's builds include Font Awesome Pro and Web Awesome Pro, which belong to Fonticons, Inc. and are licensed by
it under its own terms. Neither is covered by the licenses above, and neither is in this repository: building the
frontend from source needs your own Font Awesome Pro and Web Awesome Pro subscriptions. The UI SDK's icons are from Font
Awesome Free, under CC BY 4.0 (`clients/web/NOTICE`). Every other dependency keeps its own license.
