package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

// ResponsesToolChoiceNone verifies that tool_choice none suppresses tool calls on POST /v1/responses.
type ResponsesToolChoiceNone struct{}

func (ResponsesToolChoiceNone) Name() string { return "responses_tool_choice_none" }
func (ResponsesToolChoiceNone) Description() string {
	return "Responses API with tools disabled (POST /v1/responses, tool_choice none)"
}

func (ResponsesToolChoiceNone) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("What is the weather in San Francisco?"),
		},
		Tools:      weatherResponseTools(),
		ToolChoice: noResponseToolChoice(),
		Store:      openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses tool_choice none request failed: %w", err)
	}
	return validateResponsesToolChoiceNoneResult("responses_tool_choice_none", resp)
}

func validateResponsesToolChoiceNoneResult(suite string, resp *responses.Response) error {
	if err := validateResponseEnvelope(suite, resp); err != nil {
		return err
	}
	if hasResponseFunctionCalls(resp) {
		return fail(suite, "response contains function_call output despite tool_choice none")
	}
	return validateResponseCompletedWithOutput(suite, resp)
}
