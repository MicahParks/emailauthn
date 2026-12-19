# Export and stream events

An instance keeps its [security log](emailauthn://docs/security/security-log.md) in its own PostgreSQL database for a limited time. To keep events longer, to search them beside your other logs, or to keep a copy out of the instance's reach, export them or stream them as they are written.

| Way out                                                               | What it sends                                                               | Scope                                                  | Set up with                                                                               |
| --------------------------------------------------------------------- | --------------------------------------------------------------------------- | ------------------------------------------------------ | ----------------------------------------------------------------------------------------- |
| [Export](#export)                                                     | CSV or JSON lines of the events a filter selects, on demand.                | A project, every project you can see, or the instance. | The dashboard's **Export**, or `ExportSecurityEvents`.                                    |
| [Instance webhook](#the-instance-webhook)                             | Each event as a signed `POST`, as it is written.                            | Every project and the instance.                        | `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL` and `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET`. |
| [Stdout stream](#the-stdout-stream)                                   | Each event as one JSON line on the server's standard output, as it commits. | Every project and the instance.                        | `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true`.                                                 |
| [Project webhooks](emailauthn://docs/integrate/webhooks.md) | A project's events of the types an endpoint subscribes to.                  | One project.                                           | The project's **Webhooks** page.                                                          |

## Export

On the **Security** page, set the filters and choose **Export**, then **CSV** or **JSON lines**. The file holds every event the filters select. Instance admins export the instance's events, or every project's, from **Instance** > **Security**.

### Through the management API

`emailauthn.admin.v1.SecurityEventService.ExportSecurityEvents` takes the same `parent` and `filter` as `ListSecurityEvents` (see [Reading through the management API](emailauthn://docs/security/security-log.md#reading-through-the-management-api)) and returns the export one page at a time.

| Field       | Meaning                                                        |
| ----------- | -------------------------------------------------------------- |
| `parent`    | `projects/{project}`, `projects/-`, or `instance`. Required.   |
| `filter`    | Optional. Every field narrows.                                 |
| `format`    | `EXPORT_FORMAT_CSV` or `EXPORT_FORMAT_JSONL`. Required.        |
| `pageSize`  | Rows a page, at most 5000. Defaults to 5000.                   |
| `pageToken` | The previous page's `nextPageToken`. Empty for the first page. |

Each response carries `content`, the page's rows, and `nextPageToken`, empty after the last page. Over JSON, `content` is base64, as protobuf `bytes` always are. Rows come newest first. Concatenate the pages in order to get one file: a CSV export has its header on the first page only.

The first page writes one `security_events.exported` event, with the format and the parent, in the project for a project's export and in the instance for `projects/-` and `instance`. Later pages write nothing.

This loop exports a project's events as JSON lines with a personal access token, using `curl`, `jq`, and `base64`:

```bash
url="https://auth.example.com/api/emailauthn.admin.v1.SecurityEventService/ExportSecurityEvents"
token="ea_pat_…"
parent="projects/01a1be04-5890-7fe1-9d57-c81c4dada859"
page=""
: > events.jsonl
while :; do
  response=$(jq -n --arg parent "$parent" --arg page "$page" \
      '{parent: $parent, format: "EXPORT_FORMAT_JSONL", pageToken: $page}' |
    curl -sS --fail-with-body "$url" \
      -H "Authorization: Bearer $token" \
      -H "Content-Type: application/json" \
      --data-binary @-) || exit 1
  printf '%s' "$response" | jq -r '.content // ""' | base64 -d >> events.jsonl
  page=$(printf '%s' "$response" | jq -r '.nextPageToken // ""')
  [ -n "$page" ] || break
done
```

For CSV, write `EXPORT_FORMAT_CSV` and an `events.csv` file. To export part of the log, add a `filter` to the body, such as `filter: {startTime: "2026-12-01T00:00:00Z", endTime: "2027-01-01T00:00:00Z"}`.

### CSV

The columns, in order: `id`, `project_id`, `type`, `outcome`, `reason`, `source`, `actor_kind`, `actor_id`, `actor_label`, `agent`, `target_type`, `target_id`, `target_label`, `target_resource`, `user_id`, `email`, `session_id`, `flow_id`, `oidc_client_id`, `ip_address`, `user_agent`, `request_id`, `detail`, `created_at`.

- Values use the log's short forms: `sign_in.failed`, `failure`, `api`, `api_key`.
- `detail` is compact JSON in one cell. `created_at` is RFC 3339 in UTC.
- A cell that starts with `=`, `+`, `-`, `@`, a tab, or a carriage return is prefixed with `'`, so a spreadsheet does not run it as a formula. An address or a user agent is text an attacker can choose.
- A cell with a comma, a quote, or a line break is quoted, with its quotes doubled. Each row ends with a newline.

[What an event holds](emailauthn://docs/security/security-log.md#what-an-event-holds) maps each column to its JSON field.

### JSON lines

Each line is one event, the same `Event` object `ListSecurityEvents` returns, in proto3 JSON on one line. Enums are names, such as `EVENT_TYPE_SIGN_IN_FAILED`. The session and flow IDs are in the CSV export only.

## The instance webhook

The instance webhook posts every event of every project, and of the instance itself, to one URL of yours. It is set by two variables, not in the dashboard:

| Variable                                    | Meaning                                                                                                                                                                                                                                                                                             |
| ------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL`    | An `http` or `https` URL. It may not hold a user name or password, and it may be a private address. A secret, since it may carry a token: `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL_FILE` reads it from a file, an error at start never shows it, and a failed delivery's stored error leaves it out. |
| `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET` | The signing secret, at least 32 characters, such as `openssl rand -hex 32` prints. A secret: `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET_FILE` reads it from a file.                                                                                                                                 |

Set both or neither; the server refuses to start with one alone. The instance reads them at start: setting them adds the endpoint, and unsetting them removes it with every delivery still waiting.

Each delivery is the `Event` as JSON, posted with these headers:

| Header                   | Value                                                                    |
| ------------------------ | ------------------------------------------------------------------------ |
| `Content-Type`           | `application/json`                                                       |
| `User-Agent`             | `emailauthn-webhooks/1`                                                  |
| `EmailAuthn-Event`       | The dotted type, such as `sign_in.failed`.                               |
| `EmailAuthn-Event-Id`    | The event's ID, the same on every retry. Use it to drop a duplicate.     |
| `EmailAuthn-Delivery-Id` | This delivery's ID.                                                      |
| `EmailAuthn-Signature`   | `t={unix seconds},v1={hex HMAC-SHA256 of "{t}.{body}" under the secret}` |

Signatures, retries, and ordering work as they do for project webhooks; [Webhooks](emailauthn://docs/integrate/webhooks.md) shows the verification in each language. In short:

- A `2xx` answer within 10 seconds is success. Anything else is retried after 1 minute, 5 minutes, 30 minutes, 2 hours, 6 hours, 12 hours, and 24 hours, then given up.
- Redirects are not followed.
- Do not rely on order: a retried event arrives after events written later, and an instance with several replicas can send two batches at once. Use `createTime` to order events. Delivery is at least once, so deduplicate on `EmailAuthn-Event-Id`.
- An event whose project is deleted is still delivered, its `project.deleted` included.
- The request goes straight to the URL: `HTTPS_PROXY` and `HTTP_PROXY` are not used.
- An `https` receiver needs a certificate the instance trusts. The image trusts the public certificate authorities; `SSL_CERT_FILE` points it at another bundle.

The request carries only the headers above. You cannot add one, such as an intake's API key header. An intake that authenticates by header needs either its key in the URL's query string, where the vendor allows it, or a small relay in between. A key in the URL is a secret: set it with `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL_FILE` where your platform offers secret files, and keep the instance's environment as private as its other secrets.

## The stdout stream

With `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true`, the server writes every committed event to standard output as one JSON line. A log collector that already reads the container's output, such as a vendor's agent, picks the events up with nothing else to configure.

```json
{"time":"2026-12-12T09:30:00.412Z","level":"INFO","msg":"security_event","name":"events/01b3c6f0-2a4d-7e21-9c1b-5d0e8a7f3b42","type":"EVENT_TYPE_SIGN_IN_FAILED","createTime":"2026-12-12T09:30:00.137Z","project":"projects/01a1be04-5890-7fe1-9d57-c81c4dada859","outcome":"EVENT_OUTCOME_FAILURE","reason":"code_incorrect","actor":{"kind":"EVENT_ACTOR_KIND_API_KEY","id":"01a1be04-6c2e-7a10-8f3d-1b9e2c4d5a6f","label":"Storefront (ea_pk_abcd…)","agent":""},"email":"ada@example.com","ipAddress":"203.0.113.7","userAgent":"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15","requestId":"01b3c6f0-2a4b-7c3e-8d1f-6a2b9c0d4e5f","source":"EVENT_SOURCE_API","oidcClientId":"","detail":{"factor":"email_code","intent":"sign_in"}}
```

- **One line per event**: `time`, `level`, and `msg` first, then the `Event`'s fields in JSON. `msg` is always `security_event`.
- **Beside the server's log.** The server writes its own log to the same output. Filter on `msg` equal to `security_event` to keep only events. The stream is JSON even when `EMAILAUTHN_LOG_FORMAT` is `text`.
- **Committed events only.** The stream reads each event back from the database once its transaction commits, within about a quarter of a second, so a change that rolled back never appears.
- **Each replica emits its own.** With several replicas, collect every replica's output; each writes the events its own process wrote, once.
- **It can fall behind.** At most 100,000 events wait to be written. Past that, events are skipped and the server's log warns with how many. The database still holds them, so export the gap.

The stdout stream has no retries and no signature: it is as reliable as whatever collects the container's output.

## Sending events to Splunk, Datadog, or Elastic

There are two realistic paths:

- **The stdout stream and the vendor's collector.** The collector already reads container output, filters on `msg`, and sends with its own credentials. This path needs no new network route and no relay.
- **The instance webhook into an intake** that accepts the request as EmailAuthn sends it: a JSON body and no custom header.

| Vendor  | Stdout stream                                                                             | Instance webhook                                                                                                                          |
| ------- | ----------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| Splunk  | Docker's `splunk` logging driver, or any collector that reads container logs into Splunk. | The HTTP Event Collector's raw endpoint, with the token in the query string once query string authentication is turned on for that token. |
| Datadog | The Datadog Agent, with a label that keeps only security events.                          | Needs a relay: the logs intake takes the API key only in its `DD-API-KEY` header.                                                         |
| Elastic | Filebeat reading the container's log file.                                                | Needs a relay, or Filebeat's HTTP Endpoint input on a private address, which cannot check the signature.                                  |

The examples below use Docker Compose, with the settings in the `.env` beside the [Compose file](emailauthn://docs/deploy/docker-compose.md) and the additions in a `compose.override.yaml` next to it, which Compose reads on its own. Vendor settings change; check each against the vendor's current documentation.

### Splunk

**Through the webhook.** The HTTP Event Collector's raw endpoint takes the body as it is. Its token is normally a header, so turn on query string authentication for the token you use: in Splunk Enterprise, add `allowQueryStringAuth = true` to that token's stanza in `$SPLUNK_HOME/etc/apps/splunk_httpinput/local/inputs.conf` and restart; in Splunk Cloud, Splunk Support makes that change. The raw endpoint also asks for a channel, any GUID you choose.

```bash
EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL=https://splunk.example.com:8088/services/collector/raw?token=12345678-1234-1234-1234-1234567890AB&channel=8d3c4e1a-6f2b-4b8e-9a51-2f7c0d9e4b13&sourcetype=emailauthn:security
```

Set `EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET` beside it, as for any instance webhook. Splunk does not check the signature; the token in the URL is what authenticates the request. Each event arrives as the JSON body, so `sourcetype="emailauthn:security" | spath` extracts its fields. A token in a query string can end up in the access logs of anything between the two; Splunk's own documentation warns about the same.

**Through the stdout stream.** Docker's `splunk` logging driver sends every line the container writes to the collector, with the token in a header. With `splunk-format` set to `json`, each line that is JSON arrives as an object in the event's `line` field, beside the server's own log lines. Keep only security events in a search with `sourcetype=emailauthn | spath path=line.msg output=msg | search msg=security_event`.

```yaml
services:
  emailauthn:
    logging:
      driver: "splunk"
      options:
        splunk-url: "https://splunk.example.com:8088"
        splunk-token: "${SPLUNK_HEC_TOKEN}"
        splunk-format: "json"
        splunk-sourcetype: "emailauthn"
```

Add `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true` to `.env`, and `SPLUNK_HEC_TOKEN` to the shell or the `.env` that Compose reads for substitution.

### Datadog

**Through the stdout stream.** The Datadog Agent collects the logs of containers that carry an Autodiscovery label. An `include_at_match` rule keeps only the lines whose text matches `"msg":"security_event"`, so the server's own log stays out.

```yaml
services:
  emailauthn:
    labels:
      com.datadoghq.ad.logs: '[{"source": "emailauthn", "service": "emailauthn", "log_processing_rules": [{"type": "include_at_match", "name": "security_events", "pattern": "\"msg\":\"security_event\""}]}]'
  datadog-agent:
    image: "registry.datadoghq.com/agent:latest"
    pid: "host"
    cgroup: "host"
    environment:
      DD_API_KEY: "${DD_API_KEY}"
      DD_SITE: "datadoghq.com"
      DD_LOGS_ENABLED: "true"
    volumes:
      - "/var/run/docker.sock:/var/run/docker.sock:ro"
      - "/proc/:/host/proc/:ro"
      - "/sys/fs/cgroup/:/host/sys/fs/cgroup:ro"
      - "/var/lib/docker/containers:/var/lib/docker/containers:ro"
      - "/opt/datadog-agent/run:/opt/datadog-agent/run:rw"
```

The Agent's service follows Datadog's instructions for Docker. Add `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true` to `.env`, `DD_API_KEY` to the shell or the `.env` that Compose reads for substitution, and set `DD_SITE` to your Datadog site, such as `datadoghq.eu`. On Kubernetes with the [Helm chart](emailauthn://docs/deploy/helm.md), set the variable under `env` and the same JSON as the pod annotation `ad.datadoghq.com/emailauthn.logs` under `podAnnotations`, with the Agent running as Datadog documents for Kubernetes.

**Through the webhook.** The logs intake, `https://http-intake.logs.datadoghq.com/api/v2/logs` and its equivalent for each site, reads the API key from the `DD-API-KEY` header, which the webhook cannot send. Put a relay in between: see [A relay](#a-relay).

### Elastic

**Through the stdout stream.** Filebeat reads each container's log file, decodes the line into an `emailauthn` object, and drops everything that is not a security event. Decoding under its own key keeps the event's `source` and `type` from colliding with the fields Filebeat's index template already defines.

```yaml
filebeat.inputs:
  - type: filestream
    id: emailauthn-security-events
    paths:
      - "/var/lib/docker/containers/*/*.log"
    parsers:
      - container:
          stream: stdout
processors:
  - decode_json_fields:
      fields: ["message"]
      target: "emailauthn"
  - drop_event:
      when:
        not:
          equals:
            emailauthn.msg: "security_event"
output.elasticsearch:
  hosts: ["https://elasticsearch.example.com:9200"]
  api_key: "${ES_API_KEY}"
```

`ES_API_KEY` is an Elasticsearch API key in the form `id:api_key`. Run Filebeat as Elastic documents for Docker: as root, with `/var/lib/docker/containers` mounted read-only and this file mounted as `/usr/share/filebeat/filebeat.yml`. Add `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true` to `.env`.

**Through the webhook.** Elasticsearch authenticates every request by its `Authorization` header, and the instance's URL may not carry a user name and password, so the webhook cannot write to it directly. Filebeat's HTTP Endpoint input can receive the webhook, but it cannot check the signature: its secret-header check needs a header the webhook does not send, and its HMAC check covers the body alone, while EmailAuthn's signature covers a timestamp and the body together. Use it only on an address that nothing but the instance can reach, or use a relay.

### A relay

A relay is a small service of your own between the webhook and an intake that needs a header:

1. Verify `EmailAuthn-Signature` against the raw body and the instance webhook's secret, as [Webhooks](emailauthn://docs/integrate/webhooks.md) shows, and refuse anything else.
2. Forward the body to the intake with the header it needs: `DD-API-KEY` for Datadog's logs intake, or `Authorization: ApiKey` with an encoded API key for Elasticsearch's `_doc` endpoint.
3. Answer `2xx` only after the intake accepted the event. Any other answer makes the instance retry, so an intake outage costs nothing as long as it ends within the retry schedule.

## Retention

|                                               | Kept                | Set by                                                                                    |
| --------------------------------------------- | ------------------- | ----------------------------------------------------------------------------------------- |
| Security events                               | 365 days by default | `EMAILAUTHN_SECURITY_EVENT_RETENTION_DAYS`, from 30 to 36500 days, for the whole instance |
| Webhook deliveries and the bodies they posted | 30 days             | Fixed                                                                                     |

The server deletes events older than the retention period every 10 minutes. A deleted event cannot be exported again.

Stream the log, or export it on a schedule, when you need any of these:

- **A longer history** than the retention period, for investigations or for audits that ask for a year or more.
- **A copy the instance cannot change.** Someone with access to the database can delete rows; events that already reached your log platform stay there.
- **Correlation** with your proxy, application, and infrastructure logs, in the tool where you already search them.

[Configuration](emailauthn://docs/self-hosting/configuration.md#every-setting) lists these variables with every other setting.
