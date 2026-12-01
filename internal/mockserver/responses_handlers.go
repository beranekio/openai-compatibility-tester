package mockserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
)

func (s *Server) handleResponses(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var req struct {
		Stream             bool  `json:"stream"`
		Store              *bool `json:"store"`
		Background         *bool `json:"background"`
		PromptCacheOptions *struct {
			Prewarm *bool `json:"prewarm"`
		} `json:"prompt_cache_options"`
		Input           json.RawMessage   `json:"input"`
		Tools           []json.RawMessage `json:"tools"`
		ToolChoice      json.RawMessage   `json:"tool_choice"`
		Instructions    *string           `json:"instructions"`
		MaxOutputTokens *int64            `json:"max_output_tokens"`
		Metadata        map[string]string `json:"metadata"`
		Include         []string          `json:"include"`
		Conversation    json.RawMessage   `json:"conversation"`
		Text            *struct {
			Format *struct {
				Type   string `json:"type"`
				Strict *bool  `json:"strict"`
			} `json:"format"`
		} `json:"text"`
	}
	_ = json.Unmarshal(body, &req)

	// tool_choice none and a replayed tool result both get a plain text answer.
	if len(req.Tools) > 0 && !toolChoiceIsNone(req.ToolChoice) && !inputHasItemType(req.Input, "function_call_output") {
		toolType := firstToolType(req.Tools)
		if req.Stream {
			writeResponsesToolCallStream(w)
			return
		}
		switch toolType {
		case "web_search", "web_search_2025_08_26":
			writeResponsesHostedToolResponse(w, "web_search_call")
			return
		case "file_search":
			writeResponsesHostedToolResponse(w, "file_search_call")
			return
		case "code_interpreter":
			writeResponsesHostedToolResponse(w, "code_interpreter_call")
			return
		case "custom":
			writeResponsesCustomToolCallResponse(w, firstToolName(req.Tools))
			return
		}
		writeResponsesToolCallResponse(w)
		return
	}

	if req.Stream {
		s.writeResponsesTextStream(w, "resp-mock")
		return
	}

	status := "completed"
	if req.Background != nil && *req.Background {
		status = "queued"
	}

	id := "resp-mock"
	if req.Store != nil && *req.Store {
		id = s.store.allocateID()
	}

	outputText := "pong"
	if req.Text != nil && req.Text.Format != nil && req.Text.Format.Type == "json_schema" {
		if req.Text.Format.Strict != nil && *req.Text.Format.Strict {
			outputText = `{"answer":"pong"}`
		}
	}
	if req.Text != nil && req.Text.Format != nil && req.Text.Format.Type == "json_object" {
		outputText = `{"answer":"pong"}`
	}

	content := map[string]any{
		"type": "output_text",
		"text": outputText,
	}
	if slices.Contains(req.Include, "message.output_text.logprobs") {
		tokenBytes := []byte(outputText)
		byteValues := make([]int, len(tokenBytes))
		for i, b := range tokenBytes {
			byteValues[i] = int(b)
		}
		content["logprobs"] = []map[string]any{{
			"token":   outputText,
			"bytes":   byteValues,
			"logprob": -0.01,
			"top_logprobs": []map[string]any{{
				"token":   outputText,
				"bytes":   byteValues,
				"logprob": -0.01,
			}},
		}}
	}

	output := []map[string]any{}
	prewarm := req.PromptCacheOptions != nil && req.PromptCacheOptions.Prewarm != nil && *req.PromptCacheOptions.Prewarm
	if !prewarm {
		output = []map[string]any{
			{
				"id":      "msg-mock",
				"type":    "message",
				"role":    "assistant",
				"status":  "completed",
				"content": []map[string]any{content},
			},
		}
	}

	payload := map[string]any{
		"id":         id,
		"object":     "response",
		"status":     status,
		"model":      "gpt-4o-mini",
		"created_at": 1700000000,
		"output":     output,
	}
	if req.Instructions != nil {
		payload["instructions"] = *req.Instructions
	}
	if req.Metadata != nil {
		payload["metadata"] = req.Metadata
	}
	if conversationID := conversationIDFromRequest(req.Conversation); conversationID != "" {
		payload["conversation"] = map[string]any{"id": conversationID}
	}
	if req.MaxOutputTokens != nil {
		payload["status"] = "incomplete"
		payload["incomplete_details"] = map[string]any{"reason": "max_output_tokens"}
		payload["usage"] = map[string]any{
			"input_tokens":  10,
			"output_tokens": *req.MaxOutputTokens,
			"total_tokens":  10 + *req.MaxOutputTokens,
			"input_tokens_details": map[string]any{
				"cached_tokens": 0,
			},
			"output_tokens_details": map[string]any{
				"reasoning_tokens": 0,
			},
		}
	}

	if req.Store != nil && *req.Store {
		s.store.save(id, payload, inputItemsFromRequest(req.Input))
	}

	writeJSON(w, payload)
}

func (s *Server) writeResponsesTextStream(w http.ResponseWriter, id string) {
	if id == "" {
		id = "resp-mock"
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	seq := 0
	writeResponseStreamEvent := func(payload map[string]any) {
		payload["sequence_number"] = seq
		seq++
		data, _ := json.Marshal(payload)
		_, _ = w.Write([]byte("data: " + string(data) + "\n\n"))
	}

	writeResponseStreamEvent(map[string]any{
		"type": "response.created",
		"response": map[string]any{
			"id":         id,
			"object":     "response",
			"status":     "in_progress",
			"model":      "gpt-4o-mini",
			"created_at": 1700000000,
		},
	})
	writeResponseStreamEvent(map[string]any{
		"type": "response.in_progress",
		"response": map[string]any{
			"id":         id,
			"object":     "response",
			"status":     "in_progress",
			"model":      "gpt-4o-mini",
			"created_at": 1700000000,
		},
	})
	writeResponseStreamEvent(map[string]any{
		"type":         "response.output_item.added",
		"output_index": 0,
		"item": map[string]any{
			"id":     "msg-mock",
			"type":   "message",
			"role":   "assistant",
			"status": "in_progress",
		},
	})
	writeResponseStreamEvent(map[string]any{
		"type":          "response.content_part.added",
		"item_id":       "msg-mock",
		"output_index":  0,
		"content_index": 0,
		"part": map[string]any{
			"type": "output_text",
			"text": "",
		},
	})

	chunks := []string{"one", " two", " three"}
	for _, chunk := range chunks {
		writeResponseStreamEvent(map[string]any{
			"type":          "response.output_text.delta",
			"content_index": 0,
			"item_id":       "msg-mock",
			"output_index":  0,
			"logprobs":      []any{},
			"delta":         chunk,
		})
	}
	writeResponseStreamEvent(map[string]any{
		"type": "response.completed",
		"response": map[string]any{
			"id":         id,
			"object":     "response",
			"status":     "completed",
			"model":      "gpt-4o-mini",
			"created_at": 1700000000,
		},
	})
	_, _ = w.Write([]byte("data: [DONE]\n\n"))
}

func requestWantsJSONStream(r *http.Request) bool {
	if v := strings.ToLower(r.URL.Query().Get("stream")); v == "true" || v == "1" {
		return true
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	var req struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(body, &req)
	return req.Stream
}

func (s *Server) handleResponseGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	payload, ok := s.store.get(id)
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{
			"error": map[string]any{
				"message": "Response not found",
				"type":    "invalid_request_error",
				"param":   "id",
				"code":    "not_found",
			},
		})
		return
	}
	if requestWantsJSONStream(r) {
		s.writeResponsesTextStream(w, id)
		return
	}
	writeJSON(w, payload)
}

func (s *Server) handleResponseDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.store.delete(id) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{
			"error": map[string]any{
				"message": "Response not found",
				"type":    "invalid_request_error",
				"param":   "id",
				"code":    "not_found",
			},
		})
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleResponseCancel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	payload, ok := s.store.updateStatus(id, "cancelled")
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{
			"error": map[string]any{
				"message": "Response not found",
				"type":    "invalid_request_error",
				"param":   "id",
				"code":    "not_found",
			},
		})
		return
	}
	writeJSON(w, payload)
}

func (s *Server) handleResponseInputItems(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	items, ok := s.store.inputItemsFor(id)
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{
			"error": map[string]any{
				"message": "Response not found",
				"type":    "invalid_request_error",
				"param":   "id",
				"code":    "not_found",
			},
		})
		return
	}
	firstID := ""
	lastID := ""
	if len(items) > 0 {
		if idVal, ok := items[0]["id"].(string); ok {
			firstID = idVal
		}
		if idVal, ok := items[len(items)-1]["id"].(string); ok {
			lastID = idVal
		}
	}
	writeJSON(w, map[string]any{
		"object":   "list",
		"data":     items,
		"first_id": firstID,
		"last_id":  lastID,
		"has_more": false,
	})
}

func firstToolType(tools []json.RawMessage) string {
	for _, raw := range tools {
		var tool struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw, &tool); err != nil {
			continue
		}
		if tool.Type != "" {
			return tool.Type
		}
	}
	return ""
}

func firstToolName(tools []json.RawMessage) string {
	for _, raw := range tools {
		var tool struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(raw, &tool); err != nil {
			continue
		}
		if tool.Name != "" {
			return tool.Name
		}
	}
	return ""
}

func toolChoiceIsNone(raw json.RawMessage) bool {
	var mode string
	return json.Unmarshal(raw, &mode) == nil && mode == "none"
}

func inputHasItemType(input json.RawMessage, itemType string) bool {
	var items []struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(input, &items); err != nil {
		return false
	}
	for _, item := range items {
		if item.Type == itemType {
			return true
		}
	}
	return false
}

// conversationIDFromRequest accepts both forms of the conversation parameter: a string id or {"id": "..."}.
func conversationIDFromRequest(raw json.RawMessage) string {
	var id string
	if json.Unmarshal(raw, &id) == nil {
		return id
	}
	var object struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &object)
	return object.ID
}

func writeResponsesCustomToolCallResponse(w http.ResponseWriter, name string) {
	writeJSON(w, map[string]any{
		"id":         "resp-mock-custom-tool",
		"object":     "response",
		"status":     "completed",
		"model":      "gpt-4o-mini",
		"created_at": 1700000000,
		"output": []map[string]any{
			{
				"id":      "ctc-mock",
				"type":    "custom_tool_call",
				"status":  "completed",
				"call_id": "call_mock_custom",
				"name":    name,
				"input":   "pong",
			},
		},
	})
}

func writeResponsesHostedToolResponse(w http.ResponseWriter, callType string) {
	var call map[string]any
	switch callType {
	case "web_search_call":
		call = map[string]any{
			"id":     "ws_mock",
			"type":   "web_search_call",
			"status": "completed",
			"action": map[string]any{
				"type":  "search",
				"query": "compatibility test",
			},
		}
	case "file_search_call":
		call = map[string]any{
			"id":      "fs_mock",
			"type":    "file_search_call",
			"status":  "completed",
			"queries": []string{"compatibility test"},
			"results": []any{},
		}
	case "code_interpreter_call":
		call = map[string]any{
			"id":           "ci_mock",
			"type":         "code_interpreter_call",
			"status":       "completed",
			"code":         "print(1+1)",
			"container_id": "cntr_mock",
			"outputs": []map[string]any{
				{"type": "logs", "logs": "2"},
			},
		}
	default:
		writeResponsesToolCallResponse(w)
		return
	}
	writeJSON(w, map[string]any{
		"id":         "resp-mock-hosted-tools",
		"object":     "response",
		"status":     "completed",
		"model":      "gpt-4o-mini",
		"created_at": 1700000000,
		"output": []map[string]any{
			call,
			{
				"id":     "msg-mock",
				"type":   "message",
				"role":   "assistant",
				"status": "completed",
				"content": []map[string]any{
					{
						"type": "output_text",
						"text": "pong",
					},
				},
			},
		},
	})
}
