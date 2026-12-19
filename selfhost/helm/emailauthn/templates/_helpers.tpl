{{- define "emailauthn.name" -}}
{{- default "emailauthn" .Values.nameOverride | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "emailauthn.fullname" -}}
{{- if .Values.fullnameOverride -}}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- $name := default "emailauthn" .Values.nameOverride -}}
{{- if contains $name .Release.Name -}}
{{- .Release.Name | trunc 63 | trimSuffix "-" -}}
{{- else -}}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- define "emailauthn.instanceLabels" -}}
app.kubernetes.io/name: {{ include "emailauthn.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
{{- end -}}

{{- define "emailauthn.selectorLabels" -}}
{{ include "emailauthn.instanceLabels" . }}
app.kubernetes.io/component: server
{{- end -}}

{{- define "emailauthn.labels" -}}
helm.sh/chart: {{ printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" }}
{{ include "emailauthn.instanceLabels" . }}
app.kubernetes.io/version: {{ .Chart.AppVersion | quote }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end -}}

{{- define "emailauthn.image" -}}
{{- if .Values.image.digest -}}
{{- printf "%s@%s" .Values.image.repository .Values.image.digest -}}
{{- else -}}
{{- printf "%s:%s" .Values.image.repository (default .Chart.AppVersion .Values.image.tag) -}}
{{- end -}}
{{- end -}}

{{- define "emailauthn.serviceAccountName" -}}
{{- if .Values.serviceAccount.create -}}
{{- default (include "emailauthn.fullname" .) .Values.serviceAccount.name -}}
{{- else -}}
{{- default "default" .Values.serviceAccount.name -}}
{{- end -}}
{{- end -}}

{{- define "emailauthn.secretName" -}}
{{- default (include "emailauthn.fullname" .) .Values.secret.existingSecret -}}
{{- end -}}

{{- define "emailauthn.postgresqlName" -}}
{{- printf "%s-postgresql" (include "emailauthn.fullname" .) | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{- define "emailauthn.host" -}}
{{- (urlParse (required "publicUrl is required, such as https://auth.example.com" .Values.publicUrl)).hostname -}}
{{- end -}}

{{- define "emailauthn.podSecurityContext" -}}
runAsNonRoot: true
runAsUser: 65532
runAsGroup: 65532
fsGroup: 65532
seccompProfile:
  type: RuntimeDefault
{{- end -}}

{{- define "emailauthn.containerSecurityContext" -}}
allowPrivilegeEscalation: false
readOnlyRootFilesystem: true
capabilities:
  drop:
    - ALL
{{- end -}}

{{- define "emailauthn.validate" -}}
{{- if not .Values.admins -}}
{{- fail "admins is required: the instance admins' email addresses" -}}
{{- end -}}
{{- if and (not .Values.license.free) (not (hasKey .Values.secret.files "EMAILAUTHN_LICENSE_KEY")) -}}
{{- fail "a license is required: set license.free to community or free-trial, or add EMAILAUTHN_LICENSE_KEY to secret.files" -}}
{{- end -}}
{{- if and (eq .Values.license.free "free-trial") (not .Values.license.trialStart) -}}
{{- fail "license.trialStart is required with license.free free-trial" -}}
{{- end -}}
{{- if and .Values.postgresql.enabled (not .Values.postgresql.password) -}}
{{- fail "postgresql.password is required with postgresql.enabled, such as from `openssl rand -hex 24`" -}}
{{- end -}}
{{- if and .Values.metrics.serviceMonitor.enabled (not (hasKey .Values.secret.files "EMAILAUTHN_METRICS_TOKEN")) -}}
{{- fail "metrics.serviceMonitor needs EMAILAUTHN_METRICS_TOKEN in secret.files" -}}
{{- end -}}
{{- if not .Values.secret.existingSecret -}}
{{- $data := .Values.secret.data | default dict -}}
{{- range $variable, $key := .Values.secret.files -}}
{{- if not (hasKey $data $key) -}}
{{- if not (and $.Values.postgresql.enabled (eq $variable "EMAILAUTHN_DATABASE_URL")) -}}
{{- fail (printf "secret.data.%s is required for %s, or name your own Secret in secret.existingSecret" $key $variable) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
