{{- define "app.labels" -}}
app: {{ .Values.appName }}
version: {{ .Values.version | default "latest" }}
{{- end -}}

{{- define "app.fullname" -}}
{{ .Values.appName }}-{{ .Values.environment }}
{{- end -}}