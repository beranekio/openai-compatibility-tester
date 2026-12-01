package suites

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/openai/openai-go/v3/responses"
)

func decodeTestResponse(t *testing.T, raw string) *responses.Response {
	t.Helper()
	var resp responses.Response
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	return &resp
}

func testResponseJSON(status string, extra string, output string) string {
	if extra != "" {
		extra += ","
	}
	return `{
		"id": "resp-1",
		"object": "response",
		"created_at": 1700000000,
		"model": "gpt-4o-mini",
		"status": "` + status + `",
		` + extra + `
		"output": [` + output + `]
	}`
}

const (
	testMessageOutput = `{"id": "msg-1", "type": "message", "role": "assistant", "status": "completed",
		"content": [{"type": "output_text", "text": "pong"}]}`
	testWeatherCallOutput = `{"id": "fc-1", "type": "function_call", "status": "completed", "call_id": "call-1",
		"name": "get_weather", "arguments": "{\"location\":\"San Francisco, CA\"}"}`
	testUsageWithOutputTokens = `"usage": {"input_tokens": 10, "output_tokens": %OUT%, "total_tokens": 99,
		"input_tokens_details": {"cached_tokens": 0}, "output_tokens_details": {"reasoning_tokens": 0}}`
)

func testUsage(outputTokens string) string {
	return strings.ReplaceAll(testUsageWithOutputTokens, "%OUT%", outputTokens)
}

func TestValidateResponsesMaxOutputTokensResult(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr string
	}{
		{
			name: "incomplete with max_output_tokens passes",
			raw:  testResponseJSON("incomplete", `"incomplete_details": {"reason": "max_output_tokens"}, `+testUsage("16"), testMessageOutput),
		},
		{
			name: "completed within the limit passes",
			raw:  testResponseJSON("completed", testUsage("5"), testMessageOutput),
		},
		{
			name:    "completed without usage fails",
			raw:     testResponseJSON("completed", "", testMessageOutput),
			wantErr: "without usage",
		},
		{
			name:    "output tokens above the limit fail",
			raw:     testResponseJSON("completed", testUsage("240"), testMessageOutput),
			wantErr: "exceeds max_output_tokens",
		},
		{
			name:    "incomplete for another reason fails",
			raw:     testResponseJSON("incomplete", `"incomplete_details": {"reason": "other"}`, testMessageOutput),
			wantErr: "incomplete reason",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateResponsesMaxOutputTokensResult("responses_max_output_tokens", decodeTestResponse(t, tt.raw), 16)
			checkValidationError(t, err, tt.wantErr)
		})
	}
}

func TestValidateResponsesSingleFunctionCall(t *testing.T) {
	one := decodeTestResponse(t, testResponseJSON("completed", "", testWeatherCallOutput))
	checkValidationError(t, validateResponsesSingleFunctionCall("responses_parallel_tool_calls", one), "")

	two := decodeTestResponse(t, testResponseJSON("completed", "", testWeatherCallOutput+","+testWeatherCallOutput))
	checkValidationError(t, validateResponsesSingleFunctionCall("responses_parallel_tool_calls", two), "want at most 1")
}

func TestValidateResponsesToolChoiceNoneResult(t *testing.T) {
	text := decodeTestResponse(t, testResponseJSON("completed", "", testMessageOutput))
	checkValidationError(t, validateResponsesToolChoiceNoneResult("responses_tool_choice_none", text), "")

	call := decodeTestResponse(t, testResponseJSON("completed", "", testWeatherCallOutput))
	checkValidationError(t, validateResponsesToolChoiceNoneResult("responses_tool_choice_none", call), "despite tool_choice none")
}

func TestValidateResponsesLogprobsResult(t *testing.T) {
	withLogprobs := `{"id": "msg-1", "type": "message", "role": "assistant", "status": "completed",
		"content": [{"type": "output_text", "text": "pong", "logprobs": [
			{"token": "pong", "bytes": [112, 111, 110, 103], "logprob": -0.01,
			 "top_logprobs": [{"token": "pong", "bytes": [112, 111, 110, 103], "logprob": -0.01}]}]}]}`
	checkValidationError(t, validateResponsesLogprobsResult("responses_logprobs",
		decodeTestResponse(t, testResponseJSON("completed", "", withLogprobs)), 2), "")

	checkValidationError(t, validateResponsesLogprobsResult("responses_logprobs",
		decodeTestResponse(t, testResponseJSON("completed", "", testMessageOutput)), 2), "missing logprobs")

	checkValidationError(t, validateResponsesLogprobsResult("responses_logprobs",
		decodeTestResponse(t, testResponseJSON("completed", "", withLogprobs)), 0), "want at most 0")
}

func TestValidateResponsesCustomToolResult(t *testing.T) {
	call := `{"id": "ctc-1", "type": "custom_tool_call", "status": "completed", "call_id": "call-1",
		"name": "echo_text", "input": "pong"}`
	checkValidationError(t, validateResponsesCustomToolResult("responses_custom_tool",
		decodeTestResponse(t, testResponseJSON("completed", "", call))), "")

	checkValidationError(t, validateResponsesCustomToolResult("responses_custom_tool",
		decodeTestResponse(t, testResponseJSON("completed", "", testMessageOutput))), "no custom_tool_call")

	wrongName := strings.ReplaceAll(call, "echo_text", "other_tool")
	checkValidationError(t, validateResponsesCustomToolResult("responses_custom_tool",
		decodeTestResponse(t, testResponseJSON("completed", "", wrongName))), "custom_tool_call name")
}

func TestValidateResponseInstructionsEcho(t *testing.T) {
	const want = "Always reply with exactly the word: pong"
	same := decodeTestResponse(t, testResponseJSON("completed", `"instructions": "`+want+`"`, testMessageOutput))
	checkValidationError(t, validateResponseInstructionsEcho("responses_instructions", same, want), "")

	absent := decodeTestResponse(t, testResponseJSON("completed", "", testMessageOutput))
	checkValidationError(t, validateResponseInstructionsEcho("responses_instructions", absent, want), "")

	other := decodeTestResponse(t, testResponseJSON("completed", `"instructions": "something else"`, testMessageOutput))
	checkValidationError(t, validateResponseInstructionsEcho("responses_instructions", other, want), "response instructions is")
}

func checkValidationError(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to contain %q", err, want)
	}
}
