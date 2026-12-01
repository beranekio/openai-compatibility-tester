package suites

import (
	"context"
	"fmt"
	"time"

	"github.com/beranekio/openai-compatibility-tester/internal/config"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/conversations"
	"github.com/openai/openai-go/v3/responses"
)

// ResponsesConversation verifies POST /v1/responses with the conversation parameter.
type ResponsesConversation struct{}

func (ResponsesConversation) Name() string { return "responses_conversation" }
func (ResponsesConversation) Description() string {
	return "Responses API in a conversation (POST /v1/conversations, then POST /v1/responses with conversation)"
}

func (ResponsesConversation) Run(ctx context.Context, client openai.Client, cfg *config.Config) error {
	created, err := client.Conversations.New(ctx, conversations.ConversationNewParams{
		Items: []responses.ResponseInputItemUnionParam{{
			OfMessage: &responses.EasyInputMessageParam{
				Content: responses.EasyInputMessageContentUnionParam{
					OfString: openai.String("Remember the word: pong"),
				},
				Role: responses.EasyInputMessageRoleUser,
				Type: responses.EasyInputMessageTypeMessage,
			},
		}},
	})
	if err != nil {
		return fmt.Errorf("responses conversation create failed: %w", err)
	}
	if err := validateConversationObject("responses_conversation", created); err != nil {
		return err
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = client.Conversations.Delete(cleanupCtx, created.ID)
	}()

	resp, err := client.Responses.New(ctx, responses.ResponseNewParams{
		Model: cfg.ResponsesModel,
		Input: responses.ResponseNewParamsInputUnion{
			OfString: openai.String("Reply with the word I asked you to remember."),
		},
		Conversation: responses.ResponseNewParamsConversationUnion{
			OfString: openai.String(created.ID),
		},
	})
	if err != nil {
		return fmt.Errorf("responses conversation request failed: %w", err)
	}
	if err := validateResponseEnvelope("responses_conversation", resp); err != nil {
		return err
	}
	defer deleteStoredResponseBestEffort(client, resp.ID)

	if resp.JSON.Conversation.Valid() && resp.Conversation.ID != created.ID {
		return fail("responses_conversation", fmt.Sprintf("response conversation id is %q, want %q", resp.Conversation.ID, created.ID))
	}
	return validateResponseCompletedWithOutput("responses_conversation", resp)
}
