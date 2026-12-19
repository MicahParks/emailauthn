# Metrics and health

A self-hosted instance reports whether it is up, whether it can do its work, and how its API is being used.

## Health endpoints

| Endpoint           | Answers                                                        | Use it for                                         |
| ------------------ | -------------------------------------------------------------- | -------------------------------------------------- |
| `GET /api/healthz` | `200` with `ok`, the version, and the commit it was built from | Liveness: the process is serving.                  |
| `GET /api/readyz`  | `200` with `ready`, or `503` when PostgreSQL cannot be reached | Readiness: route traffic only while this is `200`. |

```bash
curl http://127.0.0.1:8080/api/healthz
curl http://127.0.0.1:8080/api/readyz
```

Neither needs authentication, and neither reflects the license: no license stops the API.

### The container health check

The image has a health check built in, so `docker compose ps` and an orchestrator see `healthy` or `unhealthy` without extra configuration. It runs `/emailauthn healthcheck`, which calls the readiness endpoint from inside the container. The image has no shell and no `curl`; use that command if you write a health check of your own.

```yaml
healthcheck:
  test: ["CMD", "/emailauthn", "healthcheck"]
```

## Prometheus metrics

Metrics are off until you set a token:

```dotenv
EMAILAUTHN_METRICS_TOKEN=a-long-random-string
```

After a restart, `GET /api/metrics` serves the Prometheus text format to requests that carry the token. Any other request gets `404`, as if the endpoint were not there.

```bash
curl -H "Authorization: Bearer $EMAILAUTHN_METRICS_TOKEN" http://127.0.0.1:8080/api/metrics
```

```yaml
scrape_configs:
  - job_name: emailauthn
    metrics_path: /api/metrics
    authorization:
      credentials: a-long-random-string
    static_configs:
      - targets: ["127.0.0.1:8080"]
```

| Metric                                 | Type      | Labels              |                                                                                                                                                                                                                                                                   |
| -------------------------------------- | --------- | ------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `emailauthn_rpc_requests_total`        | counter   | `procedure`, `code` | API calls handled. `code` is `ok` or the error code, such as `invalid_argument`.                                                                                                                                                                                  |
| `emailauthn_rpc_duration_seconds`      | histogram | `procedure`         | How long each call took.                                                                                                                                                                                                                                          |
| `emailauthn_http_requests_total`       | counter   | `route`, `status`   | Every other request under `/api`, `/mcp`, and `/.well-known/`: the OpenID Connect and OAuth endpoints, the JWKS, logos, inbound webhooks, health checks. `route` is the route's pattern, such as `GET /projects/{project}/.well-known/jwks.json`, or `unmatched`. |
| `emailauthn_http_duration_seconds`     | histogram | `route`             | How long each of those took.                                                                                                                                                                                                                                      |
| `emailauthn_mcp_tool_calls_total`      | counter   | `tool`, `code`      | [MCP](emailauthn://docs/manage/mcp.md) tool calls. `code` is `ok` or the error code.                                                                                                                                                                    |
| `emailauthn_mcp_tool_duration_seconds` | histogram | `tool`              | How long each tool call took.                                                                                                                                                                                                                                     |
| `emailauthn_build_info`                | gauge     | `version`, `commit` | Always 1; the labels are the running version and the commit it was built from.                                                                                                                                                                                    |

The standard Go runtime and process metrics (`go_*`, `process_*`) are exported as well. `procedure` is the method's full name, such as `emailauthn.v1.FlowService/CreateFlow`, and covers the management API, the dashboard's own API, and the hosted sign-in page's too.

Useful starting points:

- the rate of `emailauthn_rpc_requests_total` where `code` is `internal` or `unavailable`: these are the server's or the email provider's failures, not the caller's,
- the rate where `code` is `resource_exhausted` on `CreateFlow` and `AdvanceFlow`: [abuse rules](emailauthn://docs/security/abuse-protection.md) refusing sign-ins,
- the 95th percentile of `emailauthn_rpc_duration_seconds` for `AdvanceFlow`.

## Logs

The server writes structured logs to standard output, one JSON object per line.

| Variable                |                                                            |
| ----------------------- | ---------------------------------------------------------- |
| `EMAILAUTHN_LOG_LEVEL`  | `debug`, `info` (the default), `warn`, or `error`.         |
| `EMAILAUTHN_LOG_FORMAT` | `json` (the default), or `text` for reading in a terminal. |

Secrets are not logged, with one exception you choose: in [local mode](emailauthn://docs/self-hosting/quickstart.md#local-mode), every email is written to the log, sign-in codes and links included.

For what your users, accounts, and API keys did, use the [security log](emailauthn://docs/security/security-log.md); it is far more detailed than the server log.

### Security events on standard output

```dotenv
EMAILAUTHN_SECURITY_EVENTS_STDOUT=true
```

With this set, every security event is also written to standard output as one JSON line with the message `security_event`, whatever `EMAILAUTHN_LOG_FORMAT` says, so a log collector can pick events out of the stream and ship them to a SIEM. Each replica writes the events it recorded. To send them over HTTP instead, set the security event webhook. See [Export and stream events](emailauthn://docs/security/export-and-streaming.md).

## Shutdown

On `SIGTERM` the server stops accepting connections and gives requests in flight, then the sign-in emails they left to send, 20 seconds to finish, or the time in `EMAILAUTHN_SHUTDOWN_GRACE`. An email still unsent when the time is up stays **Sending** in the email log, and its person asks for another. A webhook delivery that was interrupted is attempted again after the server is back.
