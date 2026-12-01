package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
)

const responsesInstructionsText = "Always reply with exactly the word: pong"

// ResponsesInstructions verifies the instructions parameter on POST /v1/responses.
type ResponsesInstructions struct{}

func (ResponsesInstructions) Name() string { return "responses_instructions" }
func (ResponsesInstructions) Description() string {
	return "Responses API with instructions (POST /v1/responses, instructions)"
}

func (ResponsesInstructions) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model:        cfg.ResponsesModel,
		Instructions: openai.String(responsesInstructionsText),
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("Say something."),
		},
		Store: openai.Bool(false),
	})
	if err != nil {
		return fmt.Errorf("responses instructions request failed: %w", err)
	}
	if err := validateResponseEnvelope("responses_instructions", resp); err != nil {
		return err
	}
	if err := validateResponseInstructionsEcho("responses_instructions", resp, responsesInstructionsText); err != nil {
		return err
	}
	return validateResponseCompletedWithOutput("responses_instructions", resp)
}

// validateResponseInstructionsEcho checks the echoed instructions when the server returns them as a string.
// A null or absent field is tolerated because providers differ on echoing request parameters.
func validateResponseInstructionsEcho(suite string, resp *responses.Response, want string) error {
	if !resp.JSON.Instructions.Valid() {
		return nil
	}
	got := resp.Instructions.AsString()
	if got == "" || got == want {
		return nil
	}
	return fail(suite, fmt.Sprintf("response instructions is %q, want %q", got, want))
}
