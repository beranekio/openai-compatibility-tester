package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

const responsesLogprobsTop = 2

// ResponsesLogprobs verifies log probability output on POST /v1/responses.
type ResponsesLogprobs struct{}

func (ResponsesLogprobs) Name() string { return "responses_logprobs" }
func (ResponsesLogprobs) Description() string {
	return "Responses API with logprobs (POST /v1/responses, top_logprobs and include message.output_text.logprobs)"
}

func (ResponsesLogprobs) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("Reply with exactly the word: pong"),
		},
		TopLogprobs: openai.Int(responsesLogprobsTop),
		Include:     []responses.ResponseIncludable{responses.ResponseIncludableMessageOutputTextLogprobs},
		Store:       openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses logprobs request failed: %w", err)
	}
	return validateResponsesLogprobsResult("responses_logprobs", resp, responsesLogprobsTop)
}

func validateResponsesLogprobsResult(suite string, resp *responses.Response, top int) error {
	if err := validateResponseEnvelope(suite, resp); err != nil {
		return err
	}
	if string(resp.Status) != "completed" {
		if isContentFilterIncompleteResponse(resp) {
			return nil
		}
		return fail(suite, fmt.Sprintf("response status is %q, want completed", resp.Status))
	}
	if resp.OutputText() == "" {
		if responseOutputRefusal(resp) != "" {
			return nil
		}
		return fail(suite, "response produced no output text or refusal")
	}
	for _, item := range resp.Output {
		if item.Type != "message" {
			continue
		}
		for _, content := range item.Content {
			if content.Type != "output_text" || content.Text == "" {
				continue
			}
			if len(content.Logprobs) == 0 {
				return fail(suite, "output_text missing logprobs")
			}
			for _, entry := range content.Logprobs {
				if err := validateResponseOutputTextLogprob(suite, entry, top); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateResponseOutputTextLogprob(suite string, entry responses.ResponseOutputTextLogprob, top int) error {
	if !entry.JSON.Token.Valid() {
		return fail(suite, "logprob entry missing token")
	}
	if entry.JSON.Bytes.Raw() == "" {
		return fail(suite, "logprob entry missing bytes")
	}
	if !entry.JSON.Logprob.Valid() {
		return fail(suite, "logprob entry missing logprob")
	}
	if !entry.JSON.TopLogprobs.Valid() {
		return fail(suite, "logprob entry missing top_logprobs")
	}
	if len(entry.TopLogprobs) > top {
		return fail(suite, fmt.Sprintf("logprob entry has %d top_logprobs, want at most %d", len(entry.TopLogprobs), top))
	}
	for _, alt := range entry.TopLogprobs {
		if !alt.JSON.Token.Valid() {
			return fail(suite, "top_logprob entry missing token")
		}
		if !alt.JSON.Logprob.Valid() {
			return fail(suite, "top_logprob entry missing logprob")
		}
	}
	return nil
}
