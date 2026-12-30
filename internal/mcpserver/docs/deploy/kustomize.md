# Deploy with Kustomize

Deploy EmailAuthn on Kubernetes 1.30 or later from plain manifests with Kustomize, for Argo CD, Flux, or `kubectl apply -k`. A base holds what every install shares; the production overlay adds your settings and an Ingress or an HTTPRoute, and a local overlay runs local mode with its own PostgreSQL, to try it.

## Files

Fetch the base and the production overlay into the repository your cluster deploys from:

```bash
mkdir -p emailauthn/base emailauthn/overlays/production && cd emailauthn
for f in kustomization.yaml serviceaccount.yaml deployment.yaml service.yaml poddisruptionbudget.yaml; do
  curl -fsSL "https://emailauthn.com/selfhost/kubernetes/base/$f" -o "base/$f"
done
for f in kustomization.yaml emailauthn.env ingress.yaml httproute.yaml; do
  curl -fsSL "https://emailauthn.com/selfhost/kubernetes/overlays/production/$f" -o "overlays/production/$f"
done
```

**The production overlay**

kustomization.yaml:

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
namespace: emailauthn
resources:
  - ../../base
  - ingress.yaml
  # With Gateway API, use the HTTPRoute instead of the Ingress:
  # - httproute.yaml
images:
  - name: micahparks/emailauthn
    newTag: latest
replicas:
  - name: emailauthn
    count: 2
configMapGenerator:
  - name: emailauthn
    envs:
      - emailauthn.env
```

emailauthn.env:

```dotenv
# Settings that are not secret. The Secret emailauthn holds the rest, created
# before you apply this: database-url and encryption-keys, plus any key a
# _FILE variable below names.

EMAILAUTHN_PUBLIC_URL=https://auth.example.com
EMAILAUTHN_ADMINS=you@example.com

# Required: community, or free-trial with EMAILAUTHN_LICENSE_TRIAL_START; or a
# license key in the Secret under license-key, with the _FILE line below.
EMAILAUTHN_LICENSE_FREE=
#EMAILAUTHN_LICENSE_TRIAL_START=2026-12-12
#EMAILAUTHN_LICENSE_KEY_FILE=/run/secrets/emailauthn/license-key

EMAILAUTHN_SYSTEM_EMAIL_KIND=smtp
EMAILAUTHN_SYSTEM_EMAIL_FROM_ADDRESS=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_FROM_NAME=Example
EMAILAUTHN_SYSTEM_EMAIL_SMTP_HOST=smtp.example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PORT=587
EMAILAUTHN_SYSTEM_EMAIL_SMTP_USERNAME=auth@example.com
EMAILAUTHN_SYSTEM_EMAIL_SMTP_PASSWORD_FILE=/run/secrets/emailauthn/smtp-password

# The header your ingress controller or gateway writes the client's address
# into; the server takes the rightmost address in it.
EMAILAUTHN_CLIENT_IP_HEADER=X-Forwarded-For
```

ingress.yaml:

```yaml
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: emailauthn
spec:
  ingressClassName: nginx
  tls:
    - hosts:
        - auth.example.com
      secretName: auth-example-com-tls
  rules:
    - host: auth.example.com
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service:
                name: emailauthn
                port:
                  name: http
```

httproute.yaml:

```yaml
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata:
  name: emailauthn
spec:
  parentRefs:
    - name: gateway
      namespace: gateway-system
      sectionName: https
  hostnames:
    - auth.example.com
  rules:
    - matches:
        - path:
            type: PathPrefix
            value: /
      backendRefs:
        - name: emailauthn
          port: 8080
```

Edit `emailauthn.env` and the host in `ingress.yaml` (or `httproute.yaml`); the base needs no change. Kustomize turns `emailauthn.env` into a ConfigMap whose name carries a hash of its contents, so a change to a setting rolls the Deployment.

**The base**

kustomization.yaml:

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
labels:
  - pairs:
      app.kubernetes.io/name: emailauthn
    includeSelectors: true
resources:
  - serviceaccount.yaml
  - deployment.yaml
  - service.yaml
  - poddisruptionbudget.yaml
images:
  - name: micahparks/emailauthn
    newTag: latest
```

deployment.yaml:

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: emailauthn
spec:
  replicas: 2
  revisionHistoryLimit: 5
  strategy:
    type: RollingUpdate
    rollingUpdate:
      maxSurge: 1
      maxUnavailable: 0
  selector:
    matchLabels:
      app.kubernetes.io/component: server
  template:
    metadata:
      labels:
        app.kubernetes.io/component: server
    spec:
      serviceAccountName: emailauthn
      automountServiceAccountToken: false
      enableServiceLinks: false
      terminationGracePeriodSeconds: 30
      securityContext:
        runAsNonRoot: true
        runAsUser: 65532
        runAsGroup: 65532
        fsGroup: 65532
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: emailauthn
          image: micahparks/emailauthn
          ports:
            - name: http
              containerPort: 8080
              protocol: TCP
          envFrom:
            - configMapRef:
                name: emailauthn
          env:
            - name: EMAILAUTHN_DATABASE_URL_FILE
              value: /run/secrets/emailauthn/database-url
            - name: EMAILAUTHN_ENCRYPTION_KEYS_FILE
              value: /run/secrets/emailauthn/encryption-keys
            - name: GOMEMLIMIT
              valueFrom:
                resourceFieldRef:
                  resource: limits.memory
          startupProbe:
            httpGet:
              path: /api/readyz
              port: http
            periodSeconds: 2
            failureThreshold: 60
          livenessProbe:
            httpGet:
              path: /api/healthz
              port: http
            periodSeconds: 10
            timeoutSeconds: 3
            failureThreshold: 3
          readinessProbe:
            httpGet:
              path: /api/readyz
              port: http
            periodSeconds: 5
            timeoutSeconds: 3
            failureThreshold: 2
          resources:
            requests:
              cpu: 100m
              memory: 128Mi
            limits:
              memory: 512Mi
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop:
                - ALL
          volumeMounts:
            - name: secrets
              mountPath: /run/secrets/emailauthn
              readOnly: true
      volumes:
        - name: secrets
          secret:
            secretName: emailauthn
            defaultMode: 0440
      topologySpreadConstraints:
        - maxSkew: 1
          topologyKey: kubernetes.io/hostname
          whenUnsatisfiable: ScheduleAnyway
          labelSelector:
            matchLabels:
              app.kubernetes.io/name: emailauthn
              app.kubernetes.io/component: server
```

service.yaml:

```yaml
apiVersion: v1
kind: Service
metadata:
  name: emailauthn
  labels:
    app.kubernetes.io/component: server
spec:
  selector:
    app.kubernetes.io/component: server
  ports:
    - name: http
      port: 8080
      targetPort: http
      protocol: TCP
```

serviceaccount.yaml:

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: emailauthn
automountServiceAccountToken: false
```

poddisruptionbudget.yaml:

```yaml
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: emailauthn
spec:
  maxUnavailable: 1
  selector:
    matchLabels:
      app.kubernetes.io/component: server
```

The base runs two replicas spread across nodes, with a PodDisruptionBudget, a non-root user, a read-only root filesystem, no capabilities, and probes on the health endpoints. It is the same Deployment the [Helm chart](emailauthn://docs/deploy/helm.md) renders.

## Database

Point the server at PostgreSQL 18 outside these manifests: a managed service (Amazon RDS, Cloud SQL, Azure Database for PostgreSQL), or an operator such as CloudNativePG. Give EmailAuthn a database of its own; its URL goes in the Secret below.

## Secrets

The Deployment mounts the Secret `emailauthn` at `/run/secrets/emailauthn` and reads `database-url` and `encryption-keys` from it through `_FILE` variables. Create it before the first apply, outside the overlay so no secret lands in git:

```bash
kubectl create namespace emailauthn
kubectl -n emailauthn create secret generic emailauthn \
  --from-literal=database-url='postgres://emailauthn:PASSWORD@db.example.internal:5432/emailauthn' \
  --from-literal=encryption-keys="$(openssl rand -base64 32)" \
  --from-literal=smtp-password='SMTP PASSWORD'
```

Keep a copy of the encryption key outside the cluster: a backup of the database is useless without it. External Secrets or Sealed Secrets can create the same Secret from your secrets manager. For another secret, such as a license key, add its key to the Secret and its `_FILE` line to `emailauthn.env`, as `smtp-password` is. The security event webhook's URL and secret are two more:

```dotenv
EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_URL_FILE=/run/secrets/emailauthn/security-events-webhook-url
EMAILAUTHN_SECURITY_EVENTS_WEBHOOK_SECRET_FILE=/run/secrets/emailauthn/security-events-webhook-secret
```

Settings that are not secret, such as `EMAILAUTHN_SECURITY_EVENTS_STDOUT=true` or `EMAILAUTHN_BOOTSTRAP_TOKEN_SHA256` while a job provisions the instance, are plain lines in `emailauthn.env`. [Deploy](emailauthn://docs/deploy.md#what-a-deployment-may-add) lists them.

## Deploy

```bash
kubectl apply -k overlays/production
kubectl -n emailauthn rollout status deployment/emailauthn
```

With Argo CD or Flux, point an Application or a Kustomization at `overlays/production` instead.

## Check it

```bash
kubectl -n emailauthn run readyz --rm -i --restart=Never --image=micahparks/emailauthn \
  -- healthcheck -url http://emailauthn:8080/api/readyz
kubectl -n emailauthn logs deployment/emailauthn
```

The first exits `0` once the Service answers ready. A pod without a valid configuration exits, and its log names every problem.

To try the manifests without a database of your own, the local overlay adds a single PostgreSQL 18 pod and puts the server in local mode on `http://localhost:8080`, with every email written to its log. Generate its key into a file named `encryption-keys`, put your address in `EMAILAUTHN_ADMINS` in its `emailauthn.env` (local mode needs no license), and apply it to a namespace of its own:

**The local overlay**

kustomization.yaml:

```yaml
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - ../../base
  - postgres.yaml
replicas:
  - name: emailauthn
    count: 1
configMapGenerator:
  - name: emailauthn
    envs:
      - emailauthn.env
secretGenerator:
  - name: emailauthn
    files:
      - encryption-keys
    literals:
      - database-url=postgres://emailauthn:emailauthn@emailauthn-postgres:5432/emailauthn
  - name: emailauthn-postgres
    literals:
      - password=emailauthn
```

emailauthn.env:

```dotenv
# Local mode on your own machine: every email is written to the server's log
# and never sent. Reach it with
# `kubectl port-forward service/emailauthn 8080:8080`.
EMAILAUTHN_PUBLIC_URL=http://localhost:8080
EMAILAUTHN_MODE=local
EMAILAUTHN_ADMINS=you@example.com

# Local mode runs without a license. Outside it one is required: community,
# or free-trial with EMAILAUTHN_LICENSE_TRIAL_START.
EMAILAUTHN_LICENSE_FREE=
#EMAILAUTHN_LICENSE_TRIAL_START=2026-12-12
```

postgres.yaml:

```yaml
apiVersion: v1
kind: Service
metadata:
  name: emailauthn-postgres
spec:
  selector:
    app.kubernetes.io/name: emailauthn-postgres
  ports:
    - name: postgresql
      port: 5432
      targetPort: postgresql
---
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: emailauthn-postgres
spec:
  serviceName: emailauthn-postgres
  replicas: 1
  selector:
    matchLabels:
      app.kubernetes.io/name: emailauthn-postgres
  template:
    metadata:
      labels:
        app.kubernetes.io/name: emailauthn-postgres
    spec:
      automountServiceAccountToken: false
      enableServiceLinks: false
      securityContext:
        runAsNonRoot: true
        runAsUser: 999
        runAsGroup: 999
        fsGroup: 999
        seccompProfile:
          type: RuntimeDefault
      containers:
        - name: postgresql
          image: postgres:18
          ports:
            - name: postgresql
              containerPort: 5432
          env:
            - name: POSTGRES_USER
              value: emailauthn
            - name: POSTGRES_DB
              value: emailauthn
            - name: POSTGRES_PASSWORD_FILE
              value: /run/secrets/postgresql/password
          readinessProbe:
            exec:
              command: ["pg_isready", "-h", "127.0.0.1", "-U", "emailauthn", "-d", "emailauthn"]
            periodSeconds: 5
          securityContext:
            allowPrivilegeEscalation: false
            capabilities:
              drop:
                - ALL
          volumeMounts:
            - name: data
              mountPath: /var/lib/postgresql
            - name: run
              mountPath: /var/run/postgresql
            - name: password
              mountPath: /run/secrets/postgresql
              readOnly: true
      volumes:
        - name: run
          emptyDir: {}
        - name: password
          secret:
            secretName: emailauthn-postgres
            defaultMode: 0440
  volumeClaimTemplates:
    - metadata:
        name: data
      spec:
        accessModes: ["ReadWriteOnce"]
        resources:
          requests:
            storage: 1Gi
```

```bash
mkdir -p overlays/local
for f in kustomization.yaml emailauthn.env postgres.yaml; do
  curl -fsSL "https://emailauthn.com/selfhost/kubernetes/overlays/local/$f" -o "overlays/local/$f"
done
openssl rand -base64 32 > overlays/local/encryption-keys
kubectl create namespace emailauthn-local
kubectl -n emailauthn-local apply -k overlays/local
kubectl -n emailauthn-local port-forward service/emailauthn 8080:8080
```

## TLS and client IP

`ingress.yaml` serves the public URL's host through your ingress controller, with the certificate in the Secret it names; with Gateway API, swap it for `httproute.yaml` in the overlay's `resources` and name your Gateway in it.

`EMAILAUTHN_CLIENT_IP_HEADER` names the header your ingress controller or gateway writes the client's address into. The server takes its rightmost address, so `X-Forwarded-For` is right when that proxy appends the address it saw and sees the client's own address. A cloud load balancer in front of the controller must pass the client's address through (PROXY protocol, or `externalTrafficPolicy: Local`), or every request appears to come from the load balancer.

## Upgrades

Back up the database, then change `newTag` in the overlay's `images` to the new version and apply it. The first new pod migrates the schema at start while the old ones keep serving, and a server refuses a database a newer one has migrated, so rolling back means restoring the backup. A change to the Secret needs `kubectl -n emailauthn rollout restart deployment/emailauthn`, since the server reads its configuration once.
