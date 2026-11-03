{{/*
Copyright 2026 Google LLC

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/}}

{{- /*
agent-substrate.image returns the reference for one component image.
Usage: include "agent-substrate.image" (list "podcertcontroller" .)
*/}}
{{- define "agent-substrate.image" -}}
{{- $name := index . 0 -}}
{{- $ctx := index . 1 -}}
{{- $tag := $ctx.Values.images.tag -}}
{{- if not $tag -}}
{{- if eq $ctx.Chart.AppVersion "0.0.0" -}}
{{- fail "this chart is not from a release: set images.tag" -}}
{{- end -}}
{{- $tag = printf "v%s" $ctx.Chart.AppVersion -}}
{{- end -}}
{{- include "agent-substrate.mirror" (list (printf "%s/%s:%s" (trimSuffix "/" $ctx.Values.images.repository) $name $tag) $ctx) -}}
{{- end -}}

{{- /*
agent-substrate.serviceAccountAnnotations renders serviceAccounts.<name>.annotations.
Usage, after a ServiceAccount's namespace line:
  {{- include "agent-substrate.serviceAccountAnnotations" (list "atelet" .) }}
*/}}
{{- define "agent-substrate.serviceAccountAnnotations" -}}
{{- with dig (index . 0) "annotations" dict ((index . 1).Values.serviceAccounts | default dict) }}
  annotations:
    {{- toYaml . | nindent 4 }}
{{- end }}
{{- end -}}

{{- /*
agent-substrate.mirror applies global.imageRegistry to an image reference: it
replaces the registry and keeps the path and tag or digest. A reference with no
registry, such as postgres:18-alpine, gets the mirror in front.
Usage: include "agent-substrate.mirror" (list "postgres:18-alpine" .)
*/}}
{{- define "agent-substrate.mirror" -}}
{{- $ref := index . 0 -}}
{{- $mirror := trimSuffix "/" ((((index . 1).Values.global).imageRegistry) | default "") -}}
{{- if not $mirror -}}
{{- $ref -}}
{{- else -}}
{{- $parts := splitList "/" $ref -}}
{{- $first := first $parts -}}
{{- if and (gt (len $parts) 1) (or (contains "." $first) (contains ":" $first) (eq $first "localhost")) -}}
{{- printf "%s/%s" $mirror (join "/" (rest $parts)) -}}
{{- else -}}
{{- printf "%s/%s" $mirror $ref -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{- /*
agent-substrate.imagePullSecrets renders images.pullSecrets merged with
global.imagePullSecrets. Usage, after a pod template's spec line:
  {{- include "agent-substrate.imagePullSecrets" . }}
*/}}
{{- define "agent-substrate.imagePullSecrets" -}}
{{- with concat (.Values.images.pullSecrets | default list) (((.Values.global).imagePullSecrets) | default list) | uniq }}
      imagePullSecrets:
      {{- toYaml . | nindent 6 }}
{{- end }}
{{- end -}}

{{- /*
agent-substrate.imagePullPolicy renders images.pullPolicy, or
global.imagePullPolicy when it is empty. Usage, after a container's image line:
  {{- include "agent-substrate.imagePullPolicy" . }}
*/}}
{{- define "agent-substrate.imagePullPolicy" -}}
{{- with .Values.images.pullPolicy | default ((.Values.global).imagePullPolicy) }}
        imagePullPolicy: {{ . }}
{{- end }}
{{- end -}}

{{- /*
agent-substrate.actorJWTIssuer is auth.actorJWTIssuer, or the in-cluster
ate-idp-server Service when it is empty.
*/}}
{{- define "agent-substrate.actorJWTIssuer" -}}
{{- .Values.auth.actorJWTIssuer | default (printf "https://idp.%s.svc" .Release.Namespace) -}}
{{- end -}}

{{- /*
agent-substrate.bootstrapOwners is apiServer.authz.bootstrapOwners, or the
ate-client ServiceAccount when it is empty.
*/}}
{{- define "agent-substrate.bootstrapOwners" -}}
{{- .Values.apiServer.authz.bootstrapOwners | default (printf "system:serviceaccount:%s:ate-client" .Release.Namespace) -}}
{{- end -}}

{{- /*
References for charts that include agent-substrate. Helm shares named
templates with the parent chart, which calls them with its own context:
  {{ include "agent-substrate.apiAddress" . }}
*/}}
{{- define "agent-substrate.apiAddress" -}}
api.{{ .Release.Namespace }}.svc:443
{{- end -}}

{{- define "agent-substrate.routerAddress" -}}
atenet-router.{{ .Release.Namespace }}.svc:443
{{- end -}}

{{- define "agent-substrate.apiServerServiceAccount" -}}
system:serviceaccount:{{ .Release.Namespace }}:ate-api-server
{{- end -}}

{{- define "agent-substrate.clientServiceAccount" -}}
system:serviceaccount:{{ .Release.Namespace }}:ate-client
{{- end -}}
