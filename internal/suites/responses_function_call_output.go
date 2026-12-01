package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

// ResponsesFunctionCallOutput verifies a stateless tool round trip on POST /v1/responses:
// the input replays a function_call item and its function_call_output.
type ResponsesFunctionCallOutput struct{}

func (ResponsesFunctionCallOutput) Name() string { return "responses_function_call_output" }
func (ResponsesFunctionCallOutput) Description() string {
	return "Responses API tool result round trip (POST /v1/responses with function_call and function_call_output input items)"
}

func (ResponsesFunctionCallOutput) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	const callID = "call_compat_weather"
	toolOutput := responses.ResponseInputItemParamOfFunctionCallOutput(`{"temperature_c":18,"condition":"foggy"}`)
	toolOutput.OfFunctionCallOutput.CallID = openai.String(callID)

	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfInputItemList: responses.ResponseInputParam{
				responses.ResponseInputItemParamOfMessage("What is the weather in San Francisco?", responses.EasyInputMessageRoleUser),
				responses.ResponseInputItemParamOfFunctionCall(`{"location":"San Francisco, CA"}`, callID, weatherToolName),
				toolOutput,
			},
		},
		Tools: weatherResponseTools(),
		Store: openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses function_call_output request failed: %w", err)
	}
	if err := validateResponseEnvelope("responses_function_call_output", resp); err != nil {
		return err
	}
	if string(resp.Status) == "completed" {
		if hasResponseOutput(resp) || hasResponseFunctionCalls(resp) {
			return nil
		}
		return fail("responses_function_call_output", "response produced no output text, refusal, or function_call")
	}
	if isContentFilterIncompleteResponse(resp) {
		return nil
	}
	return fail("responses_function_call_output", fmt.Sprintf("response status is %q, want completed", resp.Status))
}
