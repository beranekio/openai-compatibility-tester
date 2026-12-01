package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

const (
	responsesMetadataKey   = "suite"
	responsesMetadataValue = "responses_metadata"
)

// ResponsesMetadata verifies that request metadata is returned on POST /v1/responses.
type ResponsesMetadata struct{}

func (ResponsesMetadata) Name() string { return "responses_metadata" }
func (ResponsesMetadata) Description() string {
	return "Responses API metadata round trip (POST /v1/responses, metadata)"
}

func (ResponsesMetadata) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("Reply with exactly the word: pong"),
		},
		Metadata: shared.Metadata{responsesMetadataKey: responsesMetadataValue},
		Store:    openai.Bool(true),
	})
	if err != nil {
		return fmt.Errorf("responses metadata request failed: %w", err)
	}
	if err := validateResponseEnvelope("responses_metadata", resp); err != nil {
		return err
	}
	defer deleteStoredResponseBestEffort(client, resp.ID)

	if !resp.JSON.Metadata.Valid() {
		return fail("responses_metadata", "response missing metadata")
	}
	if got := resp.Metadata[responsesMetadataKey]; got != responsesMetadataValue {
		return fail("responses_metadata", fmt.Sprintf("response metadata[%q] is %q, want %q", responsesMetadataKey, got, responsesMetadataValue))
	}
	return validateResponseCompletedWithOutput("responses_metadata", resp)
}
