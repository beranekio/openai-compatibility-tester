package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

const responsesMaxOutputTokensLimit = 16

// ResponsesMaxOutputTokens verifies that max_output_tokens truncates a response on POST /v1/responses.
type ResponsesMaxOutputTokens struct{}

func (ResponsesMaxOutputTokens) Name() string { return "responses_max_output_tokens" }
func (ResponsesMaxOutputTokens) Description() string {
	return "Responses API output limit (POST /v1/responses, max_output_tokens)"
}

func (ResponsesMaxOutputTokens) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("Write a 300-word story about a lighthouse."),
		},
		MaxOutputTokens: openai.Int(responsesMaxOutputTokensLimit),
		Store:           openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses max_output_tokens request failed: %w", err)
	}
	return validateResponsesMaxOutputTokensResult("responses_max_output_tokens", resp, responsesMaxOutputTokensLimit)
}

func validateResponsesMaxOutputTokensResult(suite string, resp *responses.Response, limit int64) error {
	if err := validateResponseEnvelope(suite, resp); err != nil {
		return err
	}
	switch string(resp.Status) {
	case "incomplete":
		if !resp.JSON.IncompleteDetails.Valid() {
			return fail(suite, "incomplete response missing incomplete_details")
		}
		switch resp.IncompleteDetails.Reason {
		case "max_output_tokens", "content_filter":
		default:
			return fail(suite, fmt.Sprintf("incomplete reason is %q, want max_output_tokens", resp.IncompleteDetails.Reason))
		}
	case "completed":
		// A completed response is only acceptable when usage proves the limit was respected.
		if !resp.JSON.Usage.Valid() {
			return fail(suite, "response completed without usage; cannot confirm max_output_tokens was applied")
		}
	default:
		return fail(suite, fmt.Sprintf("response status is %q, want incomplete", resp.Status))
	}
	if resp.JSON.Usage.Valid() && resp.Usage.OutputTokens > limit {
		return fail(suite, fmt.Sprintf("usage.output_tokens is %d, exceeds max_output_tokens %d", resp.Usage.OutputTokens, limit))
	}
	return nil
}
