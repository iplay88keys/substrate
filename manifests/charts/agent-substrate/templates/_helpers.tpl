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
{{- printf "%s/%s:%s" (trimSuffix "/" $ctx.Values.images.repository) $name $tag -}}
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
