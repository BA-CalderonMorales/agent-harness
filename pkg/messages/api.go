// Package messages preserves the public import path for existing clients.
package messages

import (
	shared "github.com/BA-CalderonMorales/agent-harness/internal/pkg/messages"
	"github.com/BA-CalderonMorales/agent-harness/pkg/types"
)

func EstimateTokens(msgs []types.Message) int { return shared.EstimateTokens(msgs) }

func CreateUserMessage(text string) types.Message { return shared.CreateUserMessage(text) }

func CreateAssistantMessage(text string) types.Message { return shared.CreateAssistantMessage(text) }

func CreateSystemMessage(text string) types.Message { return shared.CreateSystemMessage(text) }

func CreateToolResultMessage(toolUseID string, content string, isError bool) types.Message {
	return shared.CreateToolResultMessage(toolUseID, content, isError)
}

func NormalizeMessagesForAPI(messages []types.Message) []types.Message {
	return shared.NormalizeMessagesForAPI(messages)
}

func GetMessagesAfterCompactBoundary(messages []types.Message) []types.Message {
	return shared.GetMessagesAfterCompactBoundary(messages)
}

func AppendSystemContext(prompt string, ctx map[string]string) string {
	return shared.AppendSystemContext(prompt, ctx)
}

func StripSignatureBlocks(messages []types.Message) []types.Message {
	return shared.StripSignatureBlocks(messages)
}
