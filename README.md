# RAGBox

RAG-in-a-box. Vector DB + LLM + API in one helm install.

## Install

```bash
helm repo add ragbox https://sokryptk.github.io/helm-ragbox
helm install ragbox ragbox/ragbox
```

## Access

```bash
kubectl port-forward svc/ragbox-api 8000:8000
open http://localhost:8000
```

## Configuration

### Vector Database

```yaml
vectordb:
  type: qdrant  # qdrant | milvus | weaviate | chroma | external
  externalUrl: ""
```

### LLM

```yaml
llm:
  type: ollama  # ollama | vllm | openai | external
  model: tinyllama
  externalUrl: ""
  apiKey: ""
```

### Embeddings

```yaml
embeddings:
  type: ollama  # ollama | openai | external
  model: nomic-embed-text
  externalUrl: ""
  apiKey: ""
```

## API

OpenAI-compatible endpoint:

```bash
curl -X POST http://localhost:8000/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "ragbox", "messages": [{"role": "user", "content": "What is this about?"}]}'
```

Ingest documents:

```bash
curl -X POST http://localhost:8000/ingest -F "file=@document.txt"
```

## Architecture

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   RAGBox    │────▶│   Qdrant    │     │   Ollama    │
│     API     │     │  (vectors)  │     │    (LLM)    │
└─────────────┘     └─────────────┘     └─────────────┘
       │                                       ▲
       └───────────────────────────────────────┘
```

## License

MIT
