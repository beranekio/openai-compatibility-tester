package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

// ResponsesParallelToolCalls verifies that parallel_tool_calls false limits a response to one function call.
type ResponsesParallelToolCalls struct{}

func (ResponsesParallelToolCalls) Name() string { return "responses_parallel_tool_calls" }
func (ResponsesParallelToolCalls) Description() string {
	return "Responses API with parallel tool calls disabled (POST /v1/responses, parallel_tool_calls false)"
}

func (ResponsesParallelToolCalls) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("What is the weather in San Francisco and in Tokyo?"),
		},
		Tools:             weatherResponseTools(),
		ToolChoice:        requiredResponseToolChoice(),
		ParallelToolCalls: openai.Bool(false),
		Store:             openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses parallel_tool_calls request failed: %w", err)
	}
	return validateResponsesSingleFunctionCall("responses_parallel_tool_calls", resp)
}

func validateResponsesSingleFunctionCall(suite string, resp *responses.Response) error {
	if err := validateResponseForcedFunctionCall(suite, resp); err != nil {
		return err
	}
	if n := len(responseFunctionCalls(resp)); n > 1 {
		return fail(suite, fmt.Sprintf("response contains %d function_call items, want at most 1 when parallel_tool_calls is false", n))
	}
	return nil
}
