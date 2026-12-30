# Deploy to Google Cloud Run

Deploy EmailAuthn to Google Cloud Run from one service file, with Cloud SQL for PostgreSQL 18 and its secrets in Secret Manager, mounted as files.

## Files

You need `gcloud`, signed in to a project with the Cloud Run, Cloud SQL Admin, and Secret Manager APIs enabled.

```bash
curl -fsSLO https://emailauthn.com/selfhost/cloudrun/service.yaml
```

**The service**

```yaml
apiVersion: serving.knative.dev/v1
kind: Service
metadata:
  name: emailauthn
  annotations:
    run.googleapis.com/ingress: all
spec:
  template:
    metadata:
      annotations:
        autoscaling.knative.dev/minScale: "1"
        autoscaling.knative.dev/maxScale: "10"
        run.googleapis.com/cpu-throttling: "false"
        run.googleapis.com/startup-cpu-boost: "true"
        run.googleapis.com/cloudsql-instances: PROJECT:REGION:emailauthn
    spec:
      serviceAccountName: emailauthn@PROJECT.iam.gserviceaccount.com
      containerConcurrency: 80
      timeoutSeconds: 300
      containers:
        - image: docker.io/micahparks/emailauthn:latest
          ports:
            - name: http1
              containerPort: 8080
          env:
            - name: EMAILAUTHN_PUBLIC_URL
              value: https://auth.example.com
            - name: EMAILAUTHN_ADMINS
              value: you@example.com
            - name: EMAILAUTHN_LICENSE_FREE
              value: ""
            - name: EMAILAUTHN_CLIENT_IP_HEADER
              value: X-Forwarded-For
            - name: EMAILAUTHN_SYSTEM_EMAIL_KIND
              value: smtp
            - name: EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS
              value: auth@example.com
            - name: EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST
              value: smtp.example.com
            - name: EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT
              value: "587"
            - name: EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME
              value: auth@example.com
            - name: EMAILAUTHN_DATABASE_URL_FILE
              value: /secrets/database-url/value
            - name: EMAILAUTHN_ENCRYPTION_KEYS_FILE
              value: /secrets/encryption-keys/value
            - name: EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD_FILE
              value: /secrets/smtp-password/value
            - name: GOMEMLIMIT
              value: 400MiB
          resources:
            limits:
              cpu: "1"
              memory: 512Mi
          startupProbe:
            httpGet:
              path: /api/readyz
              port: 8080
            periodSeconds: 2
            failureThreshold: 60
          livenessProbe:
            httpGet:
              path: /api/healthz
              port: 8080
            periodSeconds: 10
          volumeMounts:
            - name: database-url
              mountPath: /secrets/database-url
            - name: encryption-keys
              mountPath: /secrets/encryption-keys
            - name: smtp-password
              mountPath: /secrets/smtp-password
      volumes:
        - name: database-url
          secret:
            secretName: emailauthn-database-url
            items:
              - key: latest
                path: value
        - name: encryption-keys
          secret:
            secretName: emailauthn-encryption-keys
            items:
              - key: latest
                path: value
        - name: smtp-password
          secret:
            secretName: emailauthn-smtp-password
            items:
              - key: latest
                path: value
```

Replace `PROJECT` and `REGION` with yours, and the public URL, the admins, the license, and the SMTP settings. The service keeps one instance warm (`minScale`) with CPU always allocated, so the webhook queue and the cleanup jobs keep running between requests, and scales out to ten. `GOMEMLIMIT` keeps the server within the memory limit of 512 MiB; when you raise the limit, raise it too, to about 80% of the new one, such as `800MiB` for `1Gi`.

## Database

Create a Cloud SQL instance on PostgreSQL 18, a database, and a user, in the service's region:

```bash
gcloud sql instances create emailauthn --database-version=POSTGRES_18 \
  --region=REGION --edition=enterprise --tier=db-custom-1-3840
gcloud sql databases create emailauthn --instance=emailauthn
gcloud sql users create emailauthn --instance=emailauthn --password="$(openssl rand -hex 24 | tee /dev/stderr)"
```

The `run.googleapis.com/cloudsql-instances` annotation connects the service to the instance through a Unix socket under `/cloudsql`, with no public IP allowlist. The database URL names that socket:

```text
postgres://emailauthn:PASSWORD@/emailauthn?host=/cloudsql/PROJECT:REGION:emailauthn
```

## Secrets

Each secret is a Secret Manager secret that Cloud Run mounts as a file, and the service file sets its `_FILE` variable to that file. Create them, and a service account that may read them and connect to Cloud SQL:

```bash
printf %s 'postgres://emailauthn:PASSWORD@/emailauthn?host=/cloudsql/PROJECT:REGION:emailauthn' |
  gcloud secrets create emailauthn-database-url --data-file=-
openssl rand -base64 32 | tr -d '\n' | gcloud secrets create emailauthn-encryption-keys --data-file=-
printf %s 'SMTP PASSWORD' | gcloud secrets create emailauthn-smtp-password --data-file=-

gcloud iam service-accounts create emailauthn
for secret in emailauthn-database-url emailauthn-encryption-keys emailauthn-smtp-password; do
  gcloud secrets add-iam-policy-binding "$secret" \
    --member=serviceAccount:emailauthn@PROJECT.iam.gserviceaccount.com \
    --role=roles/secretmanager.secretAccessor
done
gcloud projects add-iam-policy-binding PROJECT \
  --member=serviceAccount:emailauthn@PROJECT.iam.gserviceaccount.com \
  --role=roles/cloudsql.client
```

Another secret, such as a license key or the security event webhook's URL or secret, takes the same three steps: a Secret Manager secret the service account may read, a volume and a mount for it in `service.yaml`, and its `_FILE` variable naming `/secrets/<name>/value`, as `EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD_FILE` does. Settings that are not secret, such as `EMAILAUTHN_SECURITY_EVENTS_STDOUT` (which sends security events to Cloud Logging), or `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` while a script provisions the instance, are plain entries under `env`. [Deploy](emailauthn://docs/deploy.md#what-a-deployment-may-add) lists them.

Keep a copy of the encryption key outside Google Cloud: `gcloud secrets versions access latest --secret=emailauthn-encryption-keys` prints it. A backup of the database is useless without it.

## Deploy

```bash
gcloud run services replace service.yaml --region=REGION
gcloud run services add-iam-policy-binding emailauthn --region=REGION \
  --member=allUsers --role=roles/run.invoker
```

The second command lets anyone reach the service, as a sign-in service must be.

## Check it

```bash
gcloud run services describe emailauthn --region=REGION --format='value(status.url)'
curl "$(gcloud run services describe emailauthn --region=REGION --format='value(status.url)')/api/readyz"
```

Cloud Run sends traffic to a new revision only after its startup probe on `/api/readyz` passes, and restarts an instance whose liveness probe on `/api/healthz` fails. A server without a valid configuration exits, and the revision's logs name every problem.

## TLS and client IP

Cloud Run serves the `run.app` address over HTTPS. For your own domain, put a global external Application Load Balancer with a serverless network endpoint group in front of the service, or use a Cloud Run domain mapping where your region offers it.

Requests that reach the `run.app` address or a domain mapping carry the client's address in `X-Forwarded-For`, which the service file names in `EMAILAUTHN_CLIENT_IP_HEADER`. Google does not document the order of that header's entries, and a load balancer in front of the service appends its own address, so check the address after the first sign-in as in [Reverse proxy](emailauthn://docs/self-hosting/reverse-proxy.md#checking-it).

## Upgrades

Pin a version in the image instead of `latest`. To upgrade, back up the database (`gcloud sql backups create --instance=emailauthn`), change the image, and run `gcloud run services replace` again. The new revision migrates the schema at start while the old one keeps serving, and a server refuses a database a newer one has migrated, so rolling back means restoring the backup.
