# Air-gapped

A self-hosted instance needs PostgreSQL and a way to send email. It needs nothing else, and it never contacts emailauthn.com.

## What the server never does

- It does not call emailauthn.com: not to start, not to check a license, not to report usage.
- It does not load anything from a CDN. The dashboard, the hosted sign-in page, and these docs are served whole from the image, fonts and icons included.
- It does not fetch lists at run time. The disposable-domain list, the email templates, and the names of passkey authenticators are inside the image.
- Passkeys, passwords, authenticator apps, and recovery codes are checked inside the server, with no outside call. So are tokens: signing and verifying need only the project's own keys.

## What reaches outside, and only if you turn it on

| Feature                                                                             | Connects to                                                                                                                                                                                                                                                                                                         | Without it                                                                                                                                                                                |
| ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A project's [email provider](emailauthn://docs/manage/email-providers.md) | Your provider's API, or your SMTP server                                                                                                                                                                                                                                                                            | A project with a provider it cannot reach fails to send. Use an SMTP relay inside your network.                                                                                           |
| The system email                                                                    | The provider or SMTP server you configure                                                                                                                                                                                                                                                                           | Required outside local mode. Use an SMTP relay inside your network.                                                                                                                       |
| A project's [webhook endpoints](emailauthn://docs/integrate/webhooks.md)  | The URLs you register, which may be internal                                                                                                                                                                                                                                                                        | No events are pushed.                                                                                                                                                                     |
| The instance's security event webhook                                               | `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL`, which may be internal                                                                                                                                                                                                                                                     | Events stay in the security log; `EMAILAUTHN_SECURITY_EVENTS_STDOUT` writes them to standard output.                                                                                      |
| CAPTCHA, for a project or the dashboard                                             | Cloudflare (`challenges.cloudflare.com`), Google (`www.google.com`), or hCaptcha (`api.hcaptcha.com`)                                                                                                                                                                                                               | Leave it off. The other abuse rules still apply.                                                                                                                                          |
| A project's password breach check                                                   | `api.pwnedpasswords.com`, sending the first five characters of the password's SHA-1 hash, never the password                                                                                                                                                                                                        | Off by default, on the project's **Sign-in methods** page. If the service cannot be reached, the password is accepted. See [Passwords](emailauthn://docs/sign-in/passwords.md). |
| A project's [social providers](emailauthn://docs/sign-in/social.md)       | Each provider's own servers, such as `accounts.google.com` and `oauth2.googleapis.com`, `github.com` and `api.github.com`, or `appleid.apple.com`. For self-managed GitLab or a generic OpenID Connect provider, the issuer you enter, which must be public unless `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS` is set | Users sign in with the project's other methods. An identity provider inside your network works with `EMAILAUTHN_SOCIAL_ALLOW_PRIVATE_ISSUERS`.                                            |
| Sending-domain check                                                                | Your DNS resolver                                                                                                                                                                                                                                                                                                   | The check reports its lookups as unknown.                                                                                                                                                 |
| Amazon SES delivery events                                                          | Amazon's signing certificate, over HTTPS                                                                                                                                                                                                                                                                            | SES bounces are not recorded.                                                                                                                                                             |
| Connecting an agent to the [MCP server](emailauthn://docs/manage/mcp.md)  | The agent's metadata document at its vendor, and the keys it names, over HTTPS: for Claude Code, `claude.ai`                                                                                                                                                                                                        | No agent can connect. The skill and the docs still work offline.                                                                                                                          |

With SMTP for both kinds of email and none of the optional features, the server makes no connection to the internet at all. The MCP server is one of them: it is off until `EMAILAUTHN_MCP_ENABLED` is set, and then it makes a connection only when someone connects an agent.

## A private certificate authority

The image trusts the public certificate authorities only. If an SMTP server, a webhook endpoint, or an agent platform inside your network presents a certificate from your own CA, mount a directory holding the CA's certificate and point `SSL_CERT_DIR` at it:

```yaml
services:
  emailauthn:
    volumes:
      - "./ca:/etc/emailauthn/ca:ro"
```

```bash
SSL_CERT_DIR=/etc/emailauthn/ca
```

Put each CA certificate in `./ca` as a PEM file readable by the container's user (UID 65532), and restart the container after adding one. The public authorities stay trusted: `SSL_CERT_DIR` adds to the image's bundle. `SSL_CERT_FILE` replaces the bundle, so leave it unset unless your file holds every authority you need.

## What your users' devices need

The server being offline does not put your users offline, and a few things are loaded by them, not by the server:

- **Email clients** fetch your logo from the instance's public URL. The URL must be reachable from wherever your users read their email.
- **Browsers and apps** call the API at the public URL, and OpenID Connect clients send them to the hosted sign-in page there.
- **Your backends** fetch the JWKS from the public URL to verify tokens.
- **Browsers** load the CAPTCHA provider's widget, when CAPTCHA is on, and visit each social provider's sign-in page.

## Bring in the image

On a machine with internet access:

```bash
docker pull micahparks/emailauthn:latest
docker pull postgres:18
docker save micahparks/emailauthn:latest postgres:18 -o emailauthn-images.tar
```

Carry the file across, then on the air-gapped host:

```bash
docker load -i emailauthn-images.tar
docker compose up -d
```

Upgrade the same way: load a newer image and start it. The schema migrates when the server starts.

## License

A license key is verified inside your server against a public key the image carries, with no network call. Get the key from any machine, carry it across (it is one line of text), and set it as `EMAILAUTHN_LICENSE_KEY`. A free license needs nothing carried across. See [Licenses](emailauthn://docs/self-hosting/licenses.md).

## Agents and docs offline

The instance serves these docs itself at `/docs`, for the version it runs, with nothing fetched from outside. [`llms-full.txt`](https://emailauthn.com/llms-full.txt) is every page in one Markdown file, and the [agent skill](emailauthn://docs/build-with-ai.md) is a small archive at `/emailauthn-skill.tar.gz`, both on the instance.
