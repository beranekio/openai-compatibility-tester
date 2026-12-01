package suites

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

// ResponsesJSONObject verifies JSON mode on POST /v1/responses.
type ResponsesJSONObject struct{}

func (ResponsesJSONObject) Name() string { return "responses_json_object" }
func (ResponsesJSONObject) Description() string {
	return "Responses API JSON mode (POST /v1/responses, text.format json_object)"
}

func (ResponsesJSONObject) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	format := shared.NewResponseFormatJSONObjectParam()
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("Reply with a JSON object containing an answer field"),
		},
		Text: responses.ResponseTextConfigParam{
			Format: responses.ResponseFormatTextConfigUnionParam{
				OfJSONObject: &format,
			},
		},
		Store: openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses json_object request failed: %w", err)
	}
	if err := validateResponseEnvelope("responses_json_object", resp); err != nil {
		return err
	}
	if string(resp.Status) != "completed" {
		if isContentFilterIncompleteResponse(resp) {
			return nil
		}
		return fail("responses_json_object", fmt.Sprintf("response status is %q, want completed", resp.Status))
	}
	if responseOutputRefusal(resp) != "" {
		return nil
	}
	text := resp.OutputText()
	if text == "" {
		return fail("responses_json_object", "response produced no output text")
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return fail("responses_json_object", fmt.Sprintf("output text is not a JSON object: %v", err))
	}
	return nil
}
