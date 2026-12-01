package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

const echoCustomToolName = "echo_text"

// ResponsesCustomTool verifies custom (free-form text) tool calling on POST /v1/responses.
type ResponsesCustomTool struct{}

func (ResponsesCustomTool) Name() string { return "responses_custom_tool" }
func (ResponsesCustomTool) Description() string {
	return "Responses API with a custom tool (POST /v1/responses, tools type custom, tool_choice required)"
}

func (ResponsesCustomTool) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("Use the echo_text tool to echo the word pong."),
		},
		Tools: []responses.ToolUnionParam{{
			OfCustom: &responses.CustomToolParam{
				Name:        echoCustomToolName,
				Description: openai.String("Echo the given text. The input is the raw text to echo."),
			},
		}},
		ToolChoice: requiredResponseToolChoice(),
		Store:      openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses custom tool request failed: %w", err)
	}
	return validateResponsesCustomToolResult("responses_custom_tool", resp)
}

func validateResponsesCustomToolResult(suite string, resp *responses.Response) error {
	if err := validateResponseEnvelope(suite, resp); err != nil {
		return err
	}
	if string(resp.Status) != "completed" {
		if isContentFilterIncompleteResponse(resp) {
			return nil
		}
		return fail(suite, fmt.Sprintf("response status is %q, want completed", resp.Status))
	}
	found := false
	for _, item := range resp.Output {
		if item.Type != "custom_tool_call" {
			continue
		}
		found = true
		call := item.AsCustomToolCall()
		if call.CallID == "" {
			return fail(suite, "custom_tool_call missing call_id")
		}
		if call.Name != echoCustomToolName {
			return fail(suite, fmt.Sprintf("custom_tool_call name is %q, want %s", call.Name, echoCustomToolName))
		}
		if !call.JSON.Input.Valid() {
			return fail(suite, "custom_tool_call missing input")
		}
	}
	if found || responseOutputRefusal(resp) != "" {
		return nil
	}
	return fail(suite, "response produced no custom_tool_call output or refusal")
}
