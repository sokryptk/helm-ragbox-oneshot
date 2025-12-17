package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/qdrant/go-client/qdrant"
	openai "github.com/sashabaranov/go-openai"
)

//go:embed ui/dist/*
var uiFS embed.FS

var (
	llmClient        *openai.Client
	embeddingsClient *openai.Client
	qdrantClient     *qdrant.Client
	collection       = "documents"
	chunkSize        = 500
	chunkOverlap     = 50
	topK             = 5
	llmModel         string
	embeddingsModel  string
)

func init() {
	if v := os.Getenv("CHUNK_SIZE"); v != "" {
		chunkSize, _ = strconv.Atoi(v)
	}
	if v := os.Getenv("CHUNK_OVERLAP"); v != "" {
		chunkOverlap, _ = strconv.Atoi(v)
	}
	if v := os.Getenv("TOP_K"); v != "" {
		topK, _ = strconv.Atoi(v)
	}
	llmModel = getEnv("LLM_MODEL", "tinyllama")
	embeddingsModel = getEnv("EMBEDDINGS_MODEL", "nomic-embed-text")
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	// LLM client
	llmCfg := openai.DefaultConfig(getEnv("LLM_API_KEY", "not-needed"))
	llmCfg.BaseURL = os.Getenv("LLM_URL")
	llmClient = openai.NewClientWithConfig(llmCfg)

	// Embeddings client
	embCfg := openai.DefaultConfig(getEnv("EMBEDDINGS_API_KEY", "not-needed"))
	embCfg.BaseURL = os.Getenv("EMBEDDINGS_URL")
	embeddingsClient = openai.NewClientWithConfig(embCfg)

	// Qdrant client
	var err error
	qdrantClient, err = qdrant.NewClient(&qdrant.Config{
		Host: os.Getenv("VECTORDB_HOST"),
		Port: 6334,
	})
	if err != nil {
		log.Fatalf("qdrant: %v", err)
	}

	// API routes
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/ingest", ingestHandler)
	http.HandleFunc("/v1/chat/completions", chatHandler)
	http.HandleFunc("/query", queryHandler)

	// Serve React UI
	uiDist, _ := fs.Sub(uiFS, "ui/dist")
	http.Handle("/", http.FileServer(http.FS(uiDist)))

	log.Println("listening on :8000")
	log.Fatal(http.ListenAndServe(":8000", nil))
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func getEmbedding(ctx context.Context, text string) ([]float32, error) {
	resp, err := embeddingsClient.CreateEmbeddings(ctx, openai.EmbeddingRequest{
		Model: openai.EmbeddingModel(embeddingsModel),
		Input: []string{text},
	})
	if err != nil {
		return nil, err
	}
	return resp.Data[0].Embedding, nil
}

func chunkText(text string) []string {
	var chunks []string
	for start := 0; start < len(text); {
		end := start + chunkSize
		if end > len(text) {
			end = len(text)
		}
		chunks = append(chunks, text[start:end])
		start = end - chunkOverlap
		if start < 0 {
			start = 0
		}
		if end >= len(text) {
			break
		}
	}
	return chunks
}

func ensureCollection(ctx context.Context, dim uint64) error {
	exists, err := qdrantClient.CollectionExists(ctx, collection)
	if err != nil {
		return err
	}
	if !exists {
		return qdrantClient.CreateCollection(ctx, &qdrant.CreateCollection{
			CollectionName: collection,
			VectorsConfig: qdrant.NewVectorsConfig(&qdrant.VectorParams{
				Size:     dim,
				Distance: qdrant.Distance_Cosine,
			}),
		})
	}
	return nil
}

func ingestHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	defer file.Close()

	buf := make([]byte, header.Size)
	file.Read(buf)
	text := string(buf)

	ctx := r.Context()
	chunks := chunkText(text)

	// Get embedding dimension
	testEmb, err := getEmbedding(ctx, "test")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := ensureCollection(ctx, uint64(len(testEmb))); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var points []*qdrant.PointStruct
	for _, chunk := range chunks {
		emb, err := getEmbedding(ctx, chunk)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		points = append(points, &qdrant.PointStruct{
			Id:      qdrant.NewIDUUID(uuid.New().String()),
			Vectors: qdrant.NewVectors(emb...),
			Payload: qdrant.NewValueMap(map[string]any{
				"text":   chunk,
				"source": header.Filename,
			}),
		})
	}

	_, err = qdrantClient.Upsert(ctx, &qdrant.UpsertPoints{
		CollectionName: collection,
		Points:         points,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	json.NewEncoder(w).Encode(map[string]string{
		"message": fmt.Sprintf("Ingested %d chunks from %s", len(chunks), header.Filename),
	})
}

func retrieveContext(ctx context.Context, query string) (string, []string) {
	emb, err := getEmbedding(ctx, query)
	if err != nil {
		return "", nil
	}

	results, err := qdrantClient.Query(ctx, &qdrant.QueryPoints{
		CollectionName: collection,
		Query:          qdrant.NewQuery(emb...),
		Limit:          qdrant.PtrOf(uint64(topK)),
		WithPayload:    qdrant.NewWithPayload(true),
	})
	if err != nil || len(results) == 0 {
		return "", nil
	}

	var contextParts []string
	sourceSet := make(map[string]bool)
	for _, r := range results {
		if text, ok := r.Payload["text"]; ok {
			contextParts = append(contextParts, text.GetStringValue())
		}
		if src, ok := r.Payload["source"]; ok {
			sourceSet[src.GetStringValue()] = true
		}
	}

	var sources []string
	for s := range sourceSet {
		sources = append(sources, s)
	}
	return joinStrings(contextParts, "\n\n"), sources
}

func joinStrings(ss []string, sep string) string {
	result := ""
	for i, s := range ss {
		if i > 0 {
			result += sep
		}
		result += s
	}
	return result
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float32       `json:"temperature"`
	MaxTokens   int           `json:"max_tokens"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	ID      string       `json:"id"`
	Object  string       `json:"object"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Choices []chatChoice `json:"choices"`
	Usage   chatUsage    `json:"usage"`
}

type chatChoice struct {
	Index        int         `json:"index"`
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func chatHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx := r.Context()

	// Find last user message
	var lastUserMsg string
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == "user" {
			lastUserMsg = req.Messages[i].Content
			break
		}
	}

	// Retrieve context
	context, _ := retrieveContext(ctx, lastUserMsg)

	// Build messages
	var messages []openai.ChatCompletionMessage
	hasSystem := false
	for _, m := range req.Messages {
		content := m.Content
		if m.Role == "user" && m.Content == lastUserMsg && context != "" {
			content = fmt.Sprintf("Context from documents:\n%s\n\nUser question: %s", context, m.Content)
		}
		if m.Role == "system" {
			hasSystem = true
		}
		messages = append(messages, openai.ChatCompletionMessage{
			Role:    m.Role,
			Content: content,
		})
	}
	if !hasSystem {
		messages = append([]openai.ChatCompletionMessage{{
			Role:    "system",
			Content: "Answer based on the provided context. If no context is relevant, answer based on your knowledge.",
		}}, messages...)
	}

	model := req.Model
	if model == "ragbox" {
		model = llmModel
	}

	resp, err := llmClient.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model:       model,
		Messages:    messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(chatResponse{
		ID:      fmt.Sprintf("chatcmpl-%s", uuid.New().String()[:8]),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   req.Model,
		Choices: []chatChoice{{
			Index:        0,
			Message:      chatMessage{Role: "assistant", Content: resp.Choices[0].Message.Content},
			FinishReason: "stop",
		}},
		Usage: chatUsage{
			PromptTokens:     resp.Usage.PromptTokens,
			CompletionTokens: resp.Usage.CompletionTokens,
			TotalTokens:      resp.Usage.TotalTokens,
		},
	})
}

type queryRequest struct {
	Question string `json:"question"`
}

type queryResponse struct {
	Answer  string   `json:"answer"`
	Sources []string `json:"sources"`
}

func queryHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req queryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	context, sources := retrieveContext(ctx, req.Question)

	resp, err := llmClient.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: llmModel,
		Messages: []openai.ChatCompletionMessage{
			{Role: "system", Content: "Answer based on the provided context. If no context, say so."},
			{Role: "user", Content: fmt.Sprintf("Context:\n%s\n\nQuestion: %s", context, req.Question)},
		},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(queryResponse{
		Answer:  resp.Choices[0].Message.Content,
		Sources: sources,
	})
}
