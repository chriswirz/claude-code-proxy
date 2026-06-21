package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

var msgCounter uint64

type Config struct {
	Proxy struct {
		ListenAddr            string `json:"listen_addr"`
		ListenPort            int    `json:"listen_port"`
		UpstreamURL           string `json:"upstream_url"`
		RequestTimeoutSeconds int    `json:"request_timeout_seconds"`
		IdleTimeoutSeconds    int    `json:"idle_timeout_seconds"`
	} `json:"proxy"`
	Logging struct {
		Level  string `json:"level"`
		Format string `json:"format"`
	} `json:"logging"`
	Transform struct {
		Enabled                bool              `json:"enabled"`
		ClaudeAPIKeyRequired   bool              `json:"claude_api_key_required"`
		PassThroughAuthHeaders bool              `json:"pass_through_auth_headers"`
		ModelMap               map[string]string `json:"model_map"`
		DefaultModel           string            `json:"default_model"`
	} `json:"transform"`
	Routes map[string]string `json:"routes"`
}

var config Config

func loadConfig(filename string) error {
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("failed to read config file: %w", err)
	}

	if err := json.Unmarshal(data, &config); err != nil {
		return fmt.Errorf("failed to parse config file: %w", err)
	}

	if config.Proxy.ListenAddr == "" {
		config.Proxy.ListenAddr = "127.0.0.1"
	}
	if config.Proxy.ListenPort == 0 {
		config.Proxy.ListenPort = 8080
	}
	if config.Proxy.ListenPort < 1 || config.Proxy.ListenPort > 65535 {
		return fmt.Errorf("invalid listen_port %d: must be between 1 and 65535", config.Proxy.ListenPort)
	}
	if config.Proxy.UpstreamURL == "" {
		config.Proxy.UpstreamURL = "http://10.10.0.200:11434"
	}
	if _, err := url.Parse(config.Proxy.UpstreamURL); err != nil {
		return fmt.Errorf("invalid upstream_url %q: %w", config.Proxy.UpstreamURL, err)
	}
	if config.Proxy.RequestTimeoutSeconds == 0 {
		config.Proxy.RequestTimeoutSeconds = 300
	}
	if config.Proxy.RequestTimeoutSeconds < 0 {
		return fmt.Errorf("invalid request_timeout_seconds %d: must be non-negative", config.Proxy.RequestTimeoutSeconds)
	}
	if config.Proxy.IdleTimeoutSeconds == 0 {
		config.Proxy.IdleTimeoutSeconds = 90
	}
	if config.Proxy.IdleTimeoutSeconds < 0 {
		return fmt.Errorf("invalid idle_timeout_seconds %d: must be non-negative", config.Proxy.IdleTimeoutSeconds)
	}
	if config.Logging.Level == "" {
		config.Logging.Level = "info"
	}
	if config.Transform.DefaultModel == "" {
		config.Transform.DefaultModel = "llama3.2"
	}

	return nil
}

// ---------------------------------------------------------------------------
// Anthropic request types
// ---------------------------------------------------------------------------

type AnthropicMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"` // string or []content block
}

type AnthropicTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"input_schema,omitempty"`
}

type AnthropicRequest struct {
	Model       string             `json:"model"`
	MaxTokens   int                `json:"max_tokens,omitempty"`
	System      json.RawMessage    `json:"system,omitempty"`
	Messages    []AnthropicMessage `json:"messages"`
	Tools       []AnthropicTool    `json:"tools,omitempty"`
	Stream      bool               `json:"stream,omitempty"`
	Temperature *float64           `json:"temperature,omitempty"`
	TopP        *float64           `json:"top_p,omitempty"`
}

// ---------------------------------------------------------------------------
// OpenAI request/response types
// ---------------------------------------------------------------------------

type OpenAIToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type OpenAIToolCall struct {
	ID       string                 `json:"id"`
	Type     string                 `json:"type"`
	Function OpenAIToolCallFunction `json:"function"`
}

type OpenAIMessage struct {
	Role       string           `json:"role"`
	Content    *string          `json:"content"` // pointer: null when tool_calls present
	ToolCalls  []OpenAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

type OpenAIFunctionDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type OpenAITool struct {
	Type     string            `json:"type"`
	Function OpenAIFunctionDef `json:"function"`
}

type OpenAIRequest struct {
	Model       string          `json:"model"`
	Messages    []OpenAIMessage `json:"messages"`
	Tools       []OpenAITool    `json:"tools,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Stream      bool            `json:"stream,omitempty"`
	Temperature *float64        `json:"temperature,omitempty"`
	TopP        *float64        `json:"top_p,omitempty"`
}

type OpenAIChoice struct {
	Index        int           `json:"index"`
	Message      OpenAIMessage `json:"message"`
	FinishReason string        `json:"finish_reason"`
}

type OpenAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type OpenAIResponse struct {
	ID      string         `json:"id"`
	Object  string         `json:"object"`
	Created int64          `json:"created"`
	Model   string         `json:"model"`
	Choices []OpenAIChoice `json:"choices"`
	Usage   OpenAIUsage    `json:"usage"`
}

type OpenAIDeltaToolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function,omitempty"`
}

type OpenAIDelta struct {
	Role      string                `json:"role,omitempty"`
	Content   string                `json:"content,omitempty"`
	ToolCalls []OpenAIDeltaToolCall `json:"tool_calls,omitempty"`
}

type OpenAIChunkChoice struct {
	Index        int         `json:"index"`
	Delta        OpenAIDelta `json:"delta"`
	FinishReason *string     `json:"finish_reason"`
}

type OpenAIChunk struct {
	ID      string              `json:"id"`
	Object  string              `json:"object"`
	Created int64               `json:"created"`
	Model   string              `json:"model"`
	Choices []OpenAIChunkChoice `json:"choices"`
}

// ---------------------------------------------------------------------------
// Anthropic response types
// ---------------------------------------------------------------------------

type AnthropicContentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type AnthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type AnthropicResponse struct {
	ID           string                  `json:"id"`
	Type         string                  `json:"type"`
	Role         string                  `json:"role"`
	Content      []AnthropicContentBlock `json:"content"`
	Model        string                  `json:"model"`
	StopReason   string                  `json:"stop_reason"`
	StopSequence *string                 `json:"stop_sequence"`
	Usage        AnthropicUsage          `json:"usage"`
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func mapModel(claudeModel string) string {
	if config.Transform.ModelMap != nil {
		if mapped, ok := config.Transform.ModelMap[claudeModel]; ok {
			return mapped
		}
		for prefix, mapped := range config.Transform.ModelMap {
			if strings.HasPrefix(claudeModel, prefix) {
				return mapped
			}
		}
	}
	return config.Transform.DefaultModel
}

func strPtr(s string) *string { return &s }

// rawSystemToString handles system being either a plain string or an array of content blocks.
func rawSystemToString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var blocks []map[string]interface{}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var parts []string
		for _, b := range blocks {
			if t, ok := b["text"].(string); ok {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "")
	}
	log.Printf("rawSystemToString: failed to parse system field as string or block array: %s", string(raw))
	return ""
}

// parseContentBlocks decodes a message's content into a slice of raw block maps.
// Content may be a plain string (returned as a single text block) or a JSON array.
func parseContentBlocks(raw json.RawMessage) []map[string]interface{} {
	if len(raw) == 0 {
		return nil
	}
	// Try plain string first
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []map[string]interface{}{{"type": "text", "text": s}}
	}
	var blocks []map[string]interface{}
	if err := json.Unmarshal(raw, &blocks); err != nil {
		// If parsing fails, return nil to avoid crashing
		return nil
	}
	return blocks
}

// blocksToText extracts plain text from content blocks, ignoring non-text blocks.
func blocksToText(blocks []map[string]interface{}) string {
	if blocks == nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b["type"] == "text" {
			if t, ok := b["text"].(string); ok {
				parts = append(parts, t)
			}
		}
	}
	return strings.Join(parts, "")
}

func finishReasonToStopReason(reason string) string {
	switch reason {
	case "stop":
		return "end_turn"
	case "length":
		return "max_tokens"
	case "tool_calls":
		return "tool_use"
	default:
		return "end_turn"
	}
}

func setCORSHeaders(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
}

// ---------------------------------------------------------------------------
// Request transformation: Anthropic -> OpenAI
// ---------------------------------------------------------------------------

func transformRequestBody(body []byte) (transformed []byte, isStreaming bool, err error) {
	var req AnthropicRequest
	if err = json.Unmarshal(body, &req); err != nil {
		return nil, false, fmt.Errorf("failed to parse Anthropic request: %w", err)
	}

	var messages []OpenAIMessage

	// System prompt
	if systemText := rawSystemToString(req.System); systemText != "" {
		messages = append(messages, OpenAIMessage{Role: "system", Content: strPtr(systemText)})
	}

	// Messages
	for _, msg := range req.Messages {
		blocks := parseContentBlocks(msg.Content)

		switch msg.Role {
		case "assistant":
			oMsg, toolMsgs := anthropicAssistantToOpenAI(blocks)
			messages = append(messages, oMsg)
			messages = append(messages, toolMsgs...) // normally empty for assistant turn
		case "user":
			// User messages may contain tool_result blocks interleaved with text.
			// OpenAI requires separate "tool" role messages for each tool result.
			var toolResultMsgs []OpenAIMessage
			var textBlocks []string
			for _, b := range blocks {
				switch b["type"] {
				case "tool_result":
					id, _ := b["tool_use_id"].(string)
					content := toolResultContent(b["content"])
					toolResultMsgs = append(toolResultMsgs, OpenAIMessage{
						Role:       "tool",
						Content:    strPtr(content),
						ToolCallID: id,
					})
				case "text":
					if t, ok := b["text"].(string); ok {
						textBlocks = append(textBlocks, t)
					}
				}
			}
			// If we have both text and tool results, emit text first then tool results.
			// If only tool results, skip the text message entirely.
			if len(textBlocks) > 0 || len(toolResultMsgs) == 0 {
				text := strings.Join(textBlocks, "")
				messages = append(messages, OpenAIMessage{Role: "user", Content: strPtr(text)})
			}
			messages = append(messages, toolResultMsgs...)
		default:
			text := blocksToText(blocks)
			messages = append(messages, OpenAIMessage{Role: msg.Role, Content: strPtr(text)})
		}
	}

	// Tools
	var openAITools []OpenAITool
	for _, t := range req.Tools {
		openAITools = append(openAITools, AnthropicToolToOpenAI(t))
	}

	openaiReq := OpenAIRequest{
		Model:       mapModel(req.Model),
		Messages:    messages,
		Tools:       openAITools,
		MaxTokens:   req.MaxTokens,
		Stream:      req.Stream,
		Temperature: req.Temperature,
		TopP:        req.TopP,
	}

	transformed, err = json.Marshal(openaiReq)
	return transformed, req.Stream, err
}

// anthropicAssistantToOpenAI converts an assistant message that may contain tool_use blocks.
func anthropicAssistantToOpenAI(blocks []map[string]interface{}) (OpenAIMessage, []OpenAIMessage) {
	var toolCalls []OpenAIToolCall
	var textParts []string

	for _, b := range blocks {
		switch b["type"] {
		case "tool_use":
			id, _ := b["id"].(string)
			name, _ := b["name"].(string)
			var argsJSON string
			if input, ok := b["input"]; ok {
				if raw, err := json.Marshal(input); err == nil {
					argsJSON = string(raw)
				}
			}
			if argsJSON == "" {
				argsJSON = "{}"
			}
			toolCalls = append(toolCalls, OpenAIToolCall{
				ID:   id,
				Type: "function",
				Function: OpenAIToolCallFunction{
					Name:      name,
					Arguments: argsJSON,
				},
			})
		case "text":
			if t, ok := b["text"].(string); ok {
				textParts = append(textParts, t)
			}
		}
	}

	text := strings.Join(textParts, "")
	msg := OpenAIMessage{Role: "assistant", Content: strPtr(text)}
	if len(toolCalls) > 0 {
		msg.ToolCalls = toolCalls
		if text == "" {
			msg.Content = nil
		}
	}
	return msg, nil
}

// toolResultContent extracts the string content from a tool_result's content field,
// which may be a plain string or an array of content blocks.
func toolResultContent(raw interface{}) string {
	if raw == nil {
		return ""
	}
	switch v := raw.(type) {
	case string:
		return v
	case []interface{}:
		var parts []string
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				if t, ok := m["text"].(string); ok {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, "")
	}
	return ""
}

// AnthropicToolToOpenAI converts an Anthropic tool definition to OpenAI format.
func AnthropicToolToOpenAI(t AnthropicTool) OpenAITool {
	return OpenAITool{
		Type: "function",
		Function: OpenAIFunctionDef{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.InputSchema,
		},
	}
}

// ---------------------------------------------------------------------------
// Response transformation: OpenAI -> Anthropic (non-streaming)
// ---------------------------------------------------------------------------

func transformResponseBody(body []byte, originalModel string) ([]byte, error) {
	var resp OpenAIResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse OpenAI response: %w", err)
	}

	stopReason := "end_turn"
	var contentBlocks []AnthropicContentBlock

	if len(resp.Choices) > 0 {
		choice := resp.Choices[0]
		stopReason = finishReasonToStopReason(choice.FinishReason)

		// Text content
		if choice.Message.Content != nil && *choice.Message.Content != "" {
			contentBlocks = append(contentBlocks, AnthropicContentBlock{
				Type: "text",
				Text: *choice.Message.Content,
			})
		}

		// Tool calls → tool_use blocks
		for _, tc := range choice.Message.ToolCalls {
			var input json.RawMessage
			if tc.Function.Arguments != "" {
				input = json.RawMessage(tc.Function.Arguments)
			} else {
				input = json.RawMessage("{}")
			}
			contentBlocks = append(contentBlocks, AnthropicContentBlock{
				Type:  "tool_use",
				ID:    tc.ID,
				Name:  tc.Function.Name,
				Input: input,
			})
		}
	}

	if len(contentBlocks) == 0 {
		contentBlocks = []AnthropicContentBlock{{Type: "text", Text: ""}}
	}

	model := resp.Model
	if model == "" {
		model = originalModel
	}

	anthropicResp := AnthropicResponse{
		ID:           "msg_" + resp.ID,
		Type:         "message",
		Role:         "assistant",
		Content:      contentBlocks,
		Model:        model,
		StopReason:   stopReason,
		StopSequence: nil,
		Usage: AnthropicUsage{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
		},
	}

	return json.Marshal(anthropicResp)
}

// ---------------------------------------------------------------------------
// Streaming transformation: OpenAI SSE -> Anthropic SSE
// ---------------------------------------------------------------------------

func writeSSE(w io.Writer, event, data string) {
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
}

// accumulatedToolCall tracks a tool call being built across stream deltas.
type accumulatedToolCall struct {
	id        string
	name      string
	arguments strings.Builder
}

func transformStreamingResponse(w http.ResponseWriter, body io.Reader, originalModel, msgID string) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, canFlush := w.(http.Flusher)

	emitMessageStart := func(model string) {
		if model == "" {
			model = originalModel
		}
		startMsg, _ := json.Marshal(map[string]interface{}{
			"type": "message_start",
			"message": map[string]interface{}{
				"id":            msgID,
				"type":          "message",
				"role":          "assistant",
				"content":       []interface{}{},
				"model":         model,
				"stop_reason":   nil,
				"stop_sequence": nil,
				"usage":         map[string]int{"input_tokens": 0, "output_tokens": 0},
			},
		})
		writeSSE(w, "message_start", string(startMsg))
	}
	messageStartSent := false

	pingData, _ := json.Marshal(map[string]string{"type": "ping"})
	writeSSE(w, "ping", string(pingData))

	if canFlush {
		flusher.Flush()
	}

	// Block index 0 is reserved for the text block (opened lazily).
	textBlockStarted := false
	outputTokens := 0

	// Tool call accumulation: index → accumulatedToolCall
	toolCalls := map[int]*accumulatedToolCall{}
	// Track order in which tool call indices first appeared.
	var toolCallOrder []int

	flushText := func() {
		if !textBlockStarted {
			return
		}
		blockStop, _ := json.Marshal(map[string]interface{}{"type": "content_block_stop", "index": 0})
		writeSSE(w, "content_block_stop", string(blockStop))
		if canFlush {
			flusher.Flush()
		}
	}

	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var chunk OpenAIChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if !messageStartSent {
			emitMessageStart(chunk.Model)
			messageStartSent = true
			if canFlush {
				flusher.Flush()
			}
		}
		if len(chunk.Choices) == 0 {
			continue
		}

		choice := chunk.Choices[0]

		// Text delta
		if choice.Delta.Content != "" {
			if !textBlockStarted {
				blockStart, _ := json.Marshal(map[string]interface{}{
					"type":          "content_block_start",
					"index":         0,
					"content_block": map[string]interface{}{"type": "text", "text": ""},
				})
				writeSSE(w, "content_block_start", string(blockStart))
				textBlockStarted = true
			}
			outputTokens++
			delta, _ := json.Marshal(map[string]interface{}{
				"type":  "content_block_delta",
				"index": 0,
				"delta": map[string]string{"type": "text_delta", "text": choice.Delta.Content},
			})
			writeSSE(w, "content_block_delta", string(delta))
			if canFlush {
				flusher.Flush()
			}
		}

		// Tool call deltas — accumulate across chunks
		for _, tc := range choice.Delta.ToolCalls {
			acc, exists := toolCalls[tc.Index]
			if !exists {
				if len(toolCalls) >= 256 {
					log.Printf("streaming: too many tool call indices (%d), dropping index %d", len(toolCalls), tc.Index)
					continue
				}
				acc = &accumulatedToolCall{}
				toolCalls[tc.Index] = acc
				toolCallOrder = append(toolCallOrder, tc.Index)
			}
			if tc.ID != "" {
				acc.id = tc.ID
			}
			if tc.Function.Name != "" {
				acc.name = tc.Function.Name
			}
			acc.arguments.WriteString(tc.Function.Arguments)
		}

		if choice.FinishReason != nil && *choice.FinishReason != "" {
			flushText()

			// Emit accumulated tool_use blocks as Anthropic content blocks
			// Text block is index 0; tool blocks start at index 1 (or 0 if no text).
			baseIndex := 0
			if textBlockStarted {
				baseIndex = 1
			}

			for i, tcIdx := range toolCallOrder {
				acc := toolCalls[tcIdx]
				blockIdx := baseIndex + i
				argsJSON := acc.arguments.String()
				if argsJSON == "" {
					argsJSON = "{}"
				}

				blockStart, _ := json.Marshal(map[string]interface{}{
					"type":  "content_block_start",
					"index": blockIdx,
					"content_block": map[string]interface{}{
						"type":  "tool_use",
						"id":    acc.id,
						"name":  acc.name,
						"input": map[string]interface{}{},
					},
				})
				writeSSE(w, "content_block_start", string(blockStart))

				inputDelta, _ := json.Marshal(map[string]interface{}{
					"type":  "content_block_delta",
					"index": blockIdx,
					"delta": map[string]interface{}{
						"type":         "input_json_delta",
						"partial_json": argsJSON,
					},
				})
				writeSSE(w, "content_block_delta", string(inputDelta))

				blockStop, _ := json.Marshal(map[string]interface{}{"type": "content_block_stop", "index": blockIdx})
				writeSSE(w, "content_block_stop", string(blockStop))
			}

			sendStreamEnd(w, *choice.FinishReason, outputTokens)
			if canFlush {
				flusher.Flush()
			}
			return
		}
	}

	// Fallback if upstream closed without finish_reason
	if !messageStartSent {
		emitMessageStart("")
	}
	flushText()
	sendStreamEnd(w, "stop", outputTokens)
	if canFlush {
		flusher.Flush()
	}
}

func sendStreamEnd(w io.Writer, finishReason string, outputTokens int) {
	msgDelta, _ := json.Marshal(map[string]interface{}{
		"type":  "message_delta",
		"delta": map[string]interface{}{"stop_reason": finishReasonToStopReason(finishReason), "stop_sequence": nil},
		"usage": map[string]int{"output_tokens": outputTokens},
	})
	writeSSE(w, "message_delta", string(msgDelta))

	msgStop, _ := json.Marshal(map[string]string{"type": "message_stop"})
	writeSSE(w, "message_stop", string(msgStop))
}

// ---------------------------------------------------------------------------
// Proxy setup
// ---------------------------------------------------------------------------

func createReverseProxy(targetURL string) (*httputil.ReverseProxy, error) {
	parsedURL, err := url.Parse(targetURL)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(parsedURL)

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		if !config.Transform.PassThroughAuthHeaders {
			req.Header.Del("Authorization")
		}
		logRequest(req)
	}

	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("proxy error: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]string{"error": "upstream service unavailable"})
	}

	proxy.ModifyResponse = func(resp *http.Response) error {
		logResponse(resp)
		return nil
	}

	return proxy, nil
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// handleMessagesRequest handles /v1/messages with full Anthropic<->OpenAI transformation.
func handleMessagesRequest(w http.ResponseWriter, r *http.Request) {
	if config.Transform.ClaudeAPIKeyRequired && r.Header.Get("Authorization") == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "missing authorization header"})
		return
	}

	setCORSHeaders(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "failed to read request body", http.StatusBadRequest)
		return
	}

	// Capture original model name for use in responses
	originalModel := config.Transform.DefaultModel
	var peek map[string]interface{}
	if json.Unmarshal(bodyBytes, &peek) == nil {
		if m, ok := peek["model"].(string); ok && m != "" {
			originalModel = m
		}
	}

	var (
		upstreamBody []byte
		isStreaming  bool
	)

	if config.Transform.Enabled {
		upstreamBody, isStreaming, err = transformRequestBody(bodyBytes)
		if err != nil {
			log.Printf("request transform error: %v — forwarding original body", err)
			upstreamBody = bodyBytes
		}
	} else {
		upstreamBody = bodyBytes
	}

	upstreamPath := "/v1/chat/completions"
	if !config.Transform.Enabled {
		upstreamPath = r.URL.Path
	}
	upstreamURL := config.Proxy.UpstreamURL + upstreamPath
	upstreamReq, err := http.NewRequestWithContext(r.Context(), r.Method, upstreamURL, bytes.NewReader(upstreamBody))
	if err != nil {
		http.Error(w, "failed to create upstream request", http.StatusInternalServerError)
		return
	}
	upstreamReq.Header.Set("Content-Type", "application/json")
	if config.Transform.PassThroughAuthHeaders {
		if auth := r.Header.Get("Authorization"); auth != "" {
			upstreamReq.Header.Set("Authorization", auth)
		}
	}

	log.Printf("Proxying %s /v1/messages -> %s", r.Method, upstreamURL)

	client := &http.Client{Timeout: time.Duration(config.Proxy.RequestTimeoutSeconds) * time.Second}
	resp, err := client.Do(upstreamReq)
	if err != nil {
		log.Printf("upstream request failed: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]string{"error": "upstream service unavailable"})
		return
	}
	defer resp.Body.Close()

	log.Printf("[RESPONSE] /v1/messages -> %d", resp.StatusCode)

	if resp.StatusCode != http.StatusOK || !config.Transform.Enabled {
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
		w.WriteHeader(resp.StatusCode)
		if _, err := io.Copy(w, resp.Body); err != nil {
			log.Printf("error writing upstream response to client: %v", err)
		}
		return
	}

	msgID := fmt.Sprintf("msg_%d_%d", time.Now().UnixNano(), atomic.AddUint64(&msgCounter, 1))

	if isStreaming {
		transformStreamingResponse(w, resp.Body, originalModel, msgID)
		return
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "failed to read upstream response", http.StatusInternalServerError)
		return
	}

	transformed, err := transformResponseBody(respBytes, originalModel)
	if err != nil {
		log.Printf("response transform error: %v — forwarding original", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		w.Write(respBytes)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(transformed)
}

// handleRequest is a generic reverse proxy handler for non-messages endpoints.
func handleRequest(proxy *httputil.ReverseProxy) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		targetPath := r.URL.Path
		if mappedPath, ok := config.Routes[r.URL.Path]; ok {
			r.URL.Path = mappedPath
		}

		if config.Transform.ClaudeAPIKeyRequired && r.Header.Get("Authorization") == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "missing authorization header"})
			return
		}

		setCORSHeaders(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		log.Printf("Proxying %s %s -> %s%s", r.Method, targetPath, config.Proxy.UpstreamURL, r.URL.Path)
		proxy.ServeHTTP(w, r)
	}
}

const maxLogBodyBytes = 64 * 1024 // 64 KB cap for log body buffering

func logRequest(r *http.Request) {
	body := ""
	if r.Body != nil && r.Header.Get("Content-Type") == "application/json" {
		bodyBytes, _ := io.ReadAll(io.LimitReader(r.Body, maxLogBodyBytes))
		body = string(bodyBytes)
		// Restore body: combine already-read bytes with any remaining unread bytes.
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(bodyBytes), r.Body))
	}

	if config.Logging.Format == "json" {
		entry := map[string]interface{}{
			"timestamp": time.Now().Format(time.RFC3339),
			"type":      "request",
			"method":    r.Method,
			"path":      r.URL.Path,
			"remote":    r.RemoteAddr,
			"body_size": len(body),
		}
		jsonLog, _ := json.Marshal(entry)
		log.Println(string(jsonLog))
	} else {
		log.Printf("[REQUEST] %s %s %s (size: %d)", r.Method, r.URL.Path, r.RemoteAddr, len(body))
	}
}

func logResponse(r *http.Response) {
	if config.Logging.Format == "json" {
		entry := map[string]interface{}{
			"timestamp":   time.Now().Format(time.RFC3339),
			"type":        "response",
			"status_code": r.StatusCode,
			"path":        r.Request.URL.Path,
		}
		jsonLog, _ := json.Marshal(entry)
		log.Println(string(jsonLog))
	} else {
		log.Printf("[RESPONSE] %s -> %d", r.Request.URL.Path, r.StatusCode)
	}
}

func printClientInstructions() {
	listenAddr := config.Proxy.ListenAddr
	// If listening on all interfaces, tell the user to use localhost
	if listenAddr == "0.0.0.0" || listenAddr == "" {
		listenAddr = "localhost"
	}
	proxyURL := fmt.Sprintf("http://%s:%d", listenAddr, config.Proxy.ListenPort)
	apiKey := "dummy"
	if config.Transform.ClaudeAPIKeyRequired {
		apiKey = "<your-api-key>"
	}

	sep := strings.Repeat("-", 60)
	fmt.Println(sep)
	fmt.Println("To use Claude Code with this proxy:")
	fmt.Println()

	switch runtime.GOOS {
	case "windows":
		fmt.Println("  PowerShell:")
		fmt.Printf("    $env:ANTHROPIC_BASE_URL                       = \"%s\"\n", proxyURL)
		fmt.Printf("    $env:ANTHROPIC_API_KEY                        = \"%s\"\n", apiKey)
		fmt.Println("    $env:CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC = \"1\"")
		fmt.Println("    $env:DISABLE_PROMPT_CACHING                   = \"1\"")
		fmt.Println("    $env:DISABLE_INTERLEAVED_THINKING             = \"1\"")
		fmt.Println("    $env:CLAUDE_CODE_DISABLE_EXTENDED_THINKING    = \"1\"")
		fmt.Println("    claude")
		fmt.Println()
		fmt.Println("  CMD:")
		fmt.Printf("    set ANTHROPIC_BASE_URL=%s\n", proxyURL)
		fmt.Printf("    set ANTHROPIC_API_KEY=%s\n", apiKey)
		fmt.Println("    set CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
		fmt.Println("    set DISABLE_PROMPT_CACHING=1")
		fmt.Println("    set DISABLE_INTERLEAVED_THINKING=1")
		fmt.Println("    set CLAUDE_CODE_DISABLE_EXTENDED_THINKING=1")
		fmt.Println("    claude")
		fmt.Println()
		fmt.Println("  Permanent (PowerShell, current user):")
		fmt.Printf("    [System.Environment]::SetEnvironmentVariable(\"ANTHROPIC_BASE_URL\", \"%s\", \"User\")\n", proxyURL)
		fmt.Printf("    [System.Environment]::SetEnvironmentVariable(\"ANTHROPIC_API_KEY\", \"%s\", \"User\")\n", apiKey)
		fmt.Println("    [System.Environment]::SetEnvironmentVariable(\"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC\", \"1\", \"User\")")
		fmt.Println("    [System.Environment]::SetEnvironmentVariable(\"DISABLE_PROMPT_CACHING\", \"1\", \"User\")")
		fmt.Println("    [System.Environment]::SetEnvironmentVariable(\"DISABLE_INTERLEAVED_THINKING\", \"1\", \"User\")")
		fmt.Println("    [System.Environment]::SetEnvironmentVariable(\"CLAUDE_CODE_DISABLE_EXTENDED_THINKING\", \"1\", \"User\")")
	default:
		fmt.Println("  bash / zsh (one-off):")
		fmt.Printf("    export ANTHROPIC_BASE_URL=\"%s\"\n", proxyURL)
		fmt.Printf("    export ANTHROPIC_API_KEY=\"%s\"\n", apiKey)
		fmt.Println("    export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
		fmt.Println("    export DISABLE_PROMPT_CACHING=1")
		fmt.Println("    export DISABLE_INTERLEAVED_THINKING=1")
		fmt.Println("    export CLAUDE_CODE_DISABLE_EXTENDED_THINKING=1")
		fmt.Println("    claude")
		fmt.Println()
		fmt.Println("  Permanent (add to ~/.bashrc or ~/.zshrc):")
		fmt.Printf("    echo 'export ANTHROPIC_BASE_URL=\"%s\"' >> ~/.bashrc\n", proxyURL)
		fmt.Printf("    echo 'export ANTHROPIC_API_KEY=\"%s\"' >> ~/.bashrc\n", apiKey)
		fmt.Println("    echo 'export CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1' >> ~/.bashrc")
		fmt.Println("    echo 'export DISABLE_PROMPT_CACHING=1' >> ~/.bashrc")
		fmt.Println("    echo 'export DISABLE_INTERLEAVED_THINKING=1' >> ~/.bashrc")
		fmt.Println("    echo 'export CLAUDE_CODE_DISABLE_EXTENDED_THINKING=1' >> ~/.bashrc")
	}

	fmt.Println(sep)
}

func healthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "ok",
		"upstream":  config.Proxy.UpstreamURL,
		"timestamp": time.Now().Format(time.RFC3339),
	})
}

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := loadConfig("config.json"); err != nil {
		log.Fatalf("Configuration error: %v", err)
	}

	log.Printf("Starting Claude Code proxy %s", version)
	log.Printf("Listening on %s:%d", config.Proxy.ListenAddr, config.Proxy.ListenPort)
	log.Printf("Upstream: %s", config.Proxy.UpstreamURL)
	log.Printf("Transform enabled: %v", config.Transform.Enabled)

	proxy, err := createReverseProxy(config.Proxy.UpstreamURL)
	if err != nil {
		log.Fatalf("Failed to create proxy: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", healthCheck)
	mux.HandleFunc("/v1/messages", handleMessagesRequest)
	mux.HandleFunc("/v1/chat/completions", handleRequest(proxy))
	mux.HandleFunc("/v1/models", handleRequest(proxy))
	mux.HandleFunc("/", handleRequest(proxy))

	addr := fmt.Sprintf("%s:%d", config.Proxy.ListenAddr, config.Proxy.ListenPort)
	server := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  time.Duration(config.Proxy.RequestTimeoutSeconds) * time.Second,
		WriteTimeout: time.Duration(config.Proxy.RequestTimeoutSeconds) * time.Second,
		IdleTimeout:  time.Duration(config.Proxy.IdleTimeoutSeconds) * time.Second,
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		log.Printf("Received signal: %v, shutting down gracefully...", sig)
		if err := server.Close(); err != nil {
			log.Printf("Server close error: %v", err)
		}
	}()

	printClientInstructions()

	log.Printf("Proxy server started successfully")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
	log.Println("Proxy server stopped")
}
