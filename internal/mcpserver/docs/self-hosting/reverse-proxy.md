# Reverse proxy

The server speaks plain HTTP on port 8080 and expects a reverse proxy in front of it to terminate TLS. The proxy also has to tell the server each client's real address.

## What the proxy must do

- Serve your public URL over HTTPS and forward **every path** to `127.0.0.1:8080`, unchanged. Do not route only some of them:

  | Path            | What lives there                                                                                                                                                                                                                                                                                                                                                                                                                                  |
  | --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
  | `/api/`         | The product API, the management API, the dashboard's API, the health and metrics endpoints, each project's JWKS and [OpenID Connect](emailauthn://docs/integrate/openid-connect.md) endpoints (`/api/projects/{project}/.well-known/openid-configuration` and the rest), and the callbacks [social providers](emailauthn://docs/sign-in/social.md) send users back to (`/api/projects/{project}/social/{provider}/callback`). |
  | `/auth/`        | The hosted sign-in page OpenID Connect clients send users to.                                                                                                                                                                                                                                                                                                                                                                                     |
  | `/.well-known/` | The [MCP server](emailauthn://docs/manage/mcp.md)'s discovery documents, the passkey related-origins document, `/.well-known/webauthn`, and the agent skill's index, `/.well-known/agent-skills/`.                                                                                                                                                                                                                                      |
  | `/mcp`          | The MCP server.                                                                                                                                                                                                                                                                                                                                                                                                                                   |
  | `/`             | The dashboard and these docs.                                                                                                                                                                                                                                                                                                                                                                                                                     |

- Allow request bodies up to 1 MiB.

- Pass the client's address in a header, and overwrite whatever the client sent in that header.

- Leave the `Authorization` header and cookies as the client sent them.

The server builds its own URLs from `EMAILAUTHN_PUBLIC_URL`, not from the `Host` header, so that setting must be exactly the address your users type.

## Caddy

**Caddy**

```text
auth.example.com {
	reverse_proxy 127.0.0.1:8080
}
```

Caddy obtains the certificate, redirects HTTP to HTTPS, and sets `X-Forwarded-For` to the address it saw, ignoring what the client sent.

## nginx

**nginx**

```nginx
server {
    listen 80;
    listen [::]:80;
    server_name auth.example.com;
    return 301 https://$host$request_uri;
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name auth.example.com;

    ssl_certificate     /etc/letsencrypt/live/auth.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/auth.example.com/privkey.pem;

    client_max_body_size 1m;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_buffering off;
    }
}
```

Bring the certificate yourself, such as with Certbot. The configuration overwrites `X-Forwarded-For` with the address nginx saw, and turns off response buffering so the MCP server's event streams reach clients as they are written.

## Traefik

With Docker Compose, the Traefik overlay on the [Docker Compose](emailauthn://docs/deploy/docker-compose.md#tls-and-client-ip) page runs Traefik beside the server, obtains the certificate from Let's Encrypt, and routes to the server by its labels. Traefik replaces `X-Forwarded-For` from clients it does not trust with the address it saw.

## The client IP header

Behind a proxy, every connection the server sees comes from the proxy. Tell it which header carries the real address:

```dotenv
EMAILAUTHN_CLIENT_IP_HEADER=X-Forwarded-For
```

> **Warning:** Without this setting, every browser and app appears to come from the
> proxy's address. The per-IP limits of [abuse protection](emailauthn://docs/security/abuse-protection.md)
> then count all of them together, and with the default limit the 31st
> publishable-key or hosted sign-in in an hour is refused for everyone.

The server takes the **rightmost** address in the header. That is the one your own proxy appended, which a client cannot forge. Two consequences:

- **One proxy.** `X-Forwarded-For` works as shown: the rightmost entry is the address your proxy saw.
- **A CDN or load balancer in front of your proxy.** The rightmost entry is then the CDN's address. Have your proxy write the true client address, taken from the header your CDN documents, into a header of its own, and name that header here.

### Platforms

| In front of the server                                             | Header                                                                                                                   |
| ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| Caddy, nginx as above, Traefik                                     | `X-Forwarded-For`                                                                                                        |
| ingress-nginx and most Kubernetes ingress controllers and gateways | `X-Forwarded-For`, when the controller sees the client's own address                                                     |
| Fly.io                                                             | `Fly-Client-IP`. The rightmost `X-Forwarded-For` entry is Fly's own.                                                     |
| Google Cloud Run                                                   | `X-Forwarded-For`, without a load balancer in front                                                                      |
| Render                                                             | Not documented by Render. The [Render](emailauthn://docs/deploy/render.md) Blueprint names `CF-Connecting-IP`. |

Check the result as below whichever you use.

Only set this when the server can be reached through the proxy alone. If clients could connect to port 8080 directly, they could send the header themselves. The Compose file binds the port to `127.0.0.1` for this reason.

The address is used for the per-IP limits, for CAPTCHA verification, and in the [security log](emailauthn://docs/security/security-log.md). For calls made with a secret key, the address counted and logged is the one your backend forwards in `endUserIpAddress`, not this one.

## Checking it

Sign in to the dashboard through the proxy, then open **Instance** > **Security** as an instance admin, or a project's **Security** page. The newest event should show your own address, not the proxy's.
