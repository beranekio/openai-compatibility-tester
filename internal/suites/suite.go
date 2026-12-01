package suites

import (
	"context"
	"fmt"

	"github.com/beranekio/openai-compatibility-tester/internal/config"
	"github.com/beranekio/openai-compatibility-tester/internal/suitespec"
	"github.com/openai/openai-go/v3"
)

// Suite exercises one area of the OpenAI API through the official Go SDK.
type Suite interface {
	Name() string
	Description() string
	Run(ctx context.Context, client openai.Client, cfg *config.Config) error
}

// DeprecatedSuite is implemented by suites backed by deprecated OpenAI APIs.
type DeprecatedSuite interface {
	Suite
	Deprecated() bool
}

// IsDeprecated reports whether a suite is marked deprecated.
func IsDeprecated(suite Suite) bool {
	deprecated, ok := suite.(DeprecatedSuite)
	return ok && deprecated.Deprecated()
}

// All returns every registered compatibility suite.
func All() []Suite {
	return []Suite{
		Models{},
		ModelsGet{},
		ChatCompletions{},
		ChatCompletionsStream{},
		ChatCompletionsStreamUsage{},
		ChatCompletionsLogprobs{},
		ChatCompletionsJSON{},
		ChatCompletionsVision{},
		ChatCompletionsReasoning{},
		ChatCompletionsAudio{},
		ChatCompletionsAudioInput{},
		ChatCompletionsTools{},
		ChatCompletionsToolsStream{},
		ChatCompletionsMultiTurn{},
		ChatCompletionsGet{},
		ChatCompletionsList{},
		ChatCompletionsDelete{},
		ChatCompletionsMessages{},
		ChatCompletionsUpdate{},
		Completions{},
		CompletionsStream{},
		Embeddings{},
		EmbeddingsBatch{},
		Responses{},
		ResponsesStream{},
		ResponsesTools{},
		ResponsesToolsStream{},
		ResponsesJSON{},
		ResponsesGet{},
		ResponsesGetStream{},
		ResponsesDelete{},
		ResponsesCancel{},
		ResponsesInputItems{},
		ResponsesCompact{},
		ResponsesInputTokens{},
		ResponsesPrewarm{},
		ResponsesVision{},
		ResponsesReasoning{},
		ResponsesWebSearch{},
		ResponsesFileSearch{},
		ResponsesCodeInterpreter{},
		ResponsesMultiTurn{},
		ResponsesInstructions{},
		ResponsesMaxOutputTokens{},
		ResponsesFunctionCallOutput{},
		ResponsesToolChoiceFunction{},
		ResponsesToolChoiceNone{},
		ResponsesParallelToolCalls{},
		ResponsesLogprobs{},
		ResponsesJSONObject{},
		ResponsesMetadata{},
		ResponsesCustomTool{},
		ResponsesConversation{},
		Moderations{},
		ModerationsImage{},
		ImagesGenerations{},
		ImagesEdits{},
		ImagesVariations{},
		ImagesGenerationsStream{},
		ImagesEditsStream{},
		AudioSpeech{},
		AudioSpeechStream{},
		AudioTranscriptions{},
		AudioTranscriptionsStream{},
		AudioTranslations{},
		Files{},
		ContentProvenanceChecks{},
		Uploads{},
		UploadsCancel{},
		BatchesCreate{},
		BatchesGet{},
		BatchesCancel{},
		BatchesList{},
		Conversations{},
		VectorStores{},
		VectorStoreFiles{},
		VectorStoreFileBatches{},
		RealtimeClientSecrets{},
		RealtimeTranscriptionClientSecrets{},
		LiveSessions{},
		Containers{},
		ContainerFiles{},
		Videos{},
		VideosVariants{},
		VideosCharacters{},
		Skills{},
		SkillVersions{},
		FineTuning{},
		ChatKitSessions{},
		ChatKitThreads{},
		Agents{},
		AgentsSessions{},
		Assistants{},
		AssistantsThreads{},
		ErrorResponses{},
	}
}

// ByName maps suite names to implementations.
func ByName() map[string]Suite {
	registry := make(map[string]Suite, len(All()))
	for _, suite := range All() {
		registry[suite.Name()] = suite
	}
	return registry
}

// ModelRequirements describes which model settings selected suites need.
type ModelRequirements struct {
	Chat          bool
	Completion    bool
	Embedding     bool
	Vision        bool
	Reasoning     bool
	Image         bool
	TTS           bool
	Whisper       bool
	Transcription bool
	Realtime      bool
	Live          bool
	Video         bool
}

// RequiredModels returns which model settings must be configured for the suites.
func RequiredModels(names []string) ModelRequirements {
	var req ModelRequirements
	for _, name := range names {
		switch name {
		case "chat_completions", "chat_completions_stream", "chat_completions_stream_usage", "chat_completions_logprobs", "chat_completions_json", "chat_completions_audio", "chat_completions_audio_input", "chat_completions_tools", "chat_completions_tools_stream", "chat_completions_multi_turn", "chat_completions_get", "chat_completions_list", "chat_completions_delete", "chat_completions_messages", "chat_completions_update", "models_get", "responses", "responses_stream", "responses_tools", "responses_tools_stream", "responses_json", "responses_get", "responses_get_stream", "responses_delete", "responses_cancel", "responses_input_items", "responses_compact", "responses_input_tokens", "responses_prewarm", "responses_web_search", "responses_file_search", "responses_code_interpreter", "responses_multi_turn", "responses_instructions", "responses_max_output_tokens", "responses_function_call_output", "responses_tool_choice_function", "responses_tool_choice_none", "responses_parallel_tool_calls", "responses_logprobs", "responses_json_object", "responses_metadata", "responses_custom_tool", "responses_conversation", "batches_create", "batches_get", "batches_cancel", "batches_list", "fine_tuning", "assistants", "assistants_threads", "agents", "agents_sessions":
			req.Chat = true
		case "completions", "completions_stream":
			req.Completion = true
		case "embeddings", "embeddings_batch":
			req.Embedding = true
		case "chat_completions_vision", "responses_vision":
			req.Vision = true
		case "chat_completions_reasoning", "responses_reasoning":
			req.Reasoning = true
		case "images_generations", "images_edits", "images_generations_stream", "images_edits_stream":
			req.Image = true
		case "audio_speech", "audio_speech_stream":
			req.TTS = true
		case "audio_transcriptions", "audio_translations":
			req.Whisper = true
		case "audio_transcriptions_stream":
			req.Transcription = true
		case "realtime_client_secrets":
			req.Realtime = true
		case "live_sessions":
			req.Live = true
		case "videos", "videos_variants":
			req.Video = true
		}
	}
	return req
}

// ValidateNames reports whether every name is a registered suite.
func ValidateNames(names []string) error {
	if err := suitespec.ValidateNames(names); err != nil {
		return fmt.Errorf("%w (use --list-suites to see options)", err)
	}
	return nil
}

// Names returns sorted suite names for display.
func Names() []string {
	all := All()
	names := make([]string, len(all))
	for i, suite := range all {
		names[i] = suite.Name()
	}
	return names
}
