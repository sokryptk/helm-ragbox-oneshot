{{- define "ragbox.name" -}}
{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix "-" }}
{{- end }}

{{- define "ragbox.fullname" -}}
{{- if .Values.fullnameOverride }}
{{- .Values.fullnameOverride | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- $name := default .Chart.Name .Values.nameOverride }}
{{- if contains $name .Release.Name }}
{{- .Release.Name | trunc 63 | trimSuffix "-" }}
{{- else }}
{{- printf "%s-%s" .Release.Name $name | trunc 63 | trimSuffix "-" }}
{{- end }}
{{- end }}
{{- end }}

{{- define "ragbox.labels" -}}
helm.sh/chart: {{ .Chart.Name }}-{{ .Chart.Version }}
app.kubernetes.io/name: {{ include "ragbox.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- end }}

{{- define "ragbox.selectorLabels" -}}
app.kubernetes.io/name: {{ include "ragbox.name" . }}
app.kubernetes.io/instance: {{ .Release.Name }}
app.kubernetes.io/component: ragapi
{{- end }}

{{/* Vector DB Host (for gRPC clients) */}}
{{- define "ragbox.vectordbHost" -}}
{{- if eq .Values.vectordb.type "external" }}
{{- .Values.vectordb.externalHost | default "" }}
{{- else if eq .Values.vectordb.type "qdrant" }}
{{- printf "%s-qdrant" .Release.Name }}
{{- end }}
{{- end }}

{{/* Vector DB URL (for HTTP clients) */}}
{{- define "ragbox.vectordbUrl" -}}
{{- if eq .Values.vectordb.type "external" }}
{{- .Values.vectordb.externalUrl }}
{{- else if eq .Values.vectordb.type "qdrant" }}
{{- printf "http://%s-qdrant:6333" .Release.Name }}
{{- else if eq .Values.vectordb.type "milvus" }}
{{- printf "http://%s-milvus:19530" .Release.Name }}
{{- else if eq .Values.vectordb.type "weaviate" }}
{{- printf "http://%s-weaviate:8080" .Release.Name }}
{{- else if eq .Values.vectordb.type "chroma" }}
{{- printf "http://%s-chroma:8000" .Release.Name }}
{{- end }}
{{- end }}

{{/* LLM URL */}}
{{- define "ragbox.llmUrl" -}}
{{- if or (eq .Values.llm.type "external") (eq .Values.llm.type "openai") }}
{{- .Values.llm.externalUrl | default "https://api.openai.com/v1" }}
{{- else if eq .Values.llm.type "ollama" }}
{{- printf "http://%s-ollama:11434/v1" .Release.Name }}
{{- else if eq .Values.llm.type "vllm" }}
{{- printf "http://%s-vllm:8000/v1" .Release.Name }}
{{- end }}
{{- end }}

{{/* Embeddings URL */}}
{{- define "ragbox.embeddingsUrl" -}}
{{- if or (eq .Values.embeddings.type "external") (eq .Values.embeddings.type "openai") }}
{{- .Values.embeddings.externalUrl | default "https://api.openai.com/v1" }}
{{- else if eq .Values.embeddings.type "ollama" }}
{{- printf "http://%s-ollama:11434/v1" .Release.Name }}
{{- end }}
{{- end }}
