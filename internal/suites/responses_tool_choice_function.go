package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

// ResponsesToolChoiceFunction verifies a named function tool_choice on POST /v1/responses.
type ResponsesToolChoiceFunction struct{}

func (ResponsesToolChoiceFunction) Name() string { return "responses_tool_choice_function" }
func (ResponsesToolChoiceFunction) Description() string {
	return "Responses API with a named tool_choice (POST /v1/responses, tool_choice {type: function, name})"
}

func (ResponsesToolChoiceFunction) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("What is the weather in San Francisco?"),
		},
		Tools:      weatherResponseTools(),
		ToolChoice: weatherFunctionResponseToolChoice(),
		Store:      openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses tool_choice function request failed: %w", err)
	}
	return validateResponseForcedFunctionCall("responses_tool_choice_function", resp)
}
