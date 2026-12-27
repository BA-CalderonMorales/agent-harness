// Package types preserves the public import path for existing clients.
package types

import (
	shared "github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

type StreamEvent = shared.StreamEvent
type StreamRequestStart = shared.StreamRequestStart
type StreamMessage = shared.StreamMessage
type StreamTextDelta = shared.StreamTextDelta
type StreamToolUse = shared.StreamToolUse
type StreamThinking = shared.StreamThinking
type StreamContextCompacted = shared.StreamContextCompacted
type TombstoneMessage = shared.TombstoneMessage
type ProgressMessage = shared.ProgressMessage
type StreamError = shared.StreamError
type StreamTerminal = shared.StreamTerminal
type LLMEvent = shared.LLMEvent
type LLMTextDelta = shared.LLMTextDelta
type LLMReasoningDelta = shared.LLMReasoningDelta
type LLMToolUseDelta = shared.LLMToolUseDelta
type LLMMessageStart = shared.LLMMessageStart
type LLMMessageStop = shared.LLMMessageStop
type LLMError = shared.LLMError
type MessageRole = shared.MessageRole
type ContentBlock = shared.ContentBlock
type TextBlock = shared.TextBlock
type ToolUseBlock = shared.ToolUseBlock
type ToolResultBlock = shared.ToolResultBlock
type ThinkingBlock = shared.ThinkingBlock
type Message = shared.Message
type QuerySource = shared.QuerySource
type TokenUsage = shared.TokenUsage

const RoleUser = shared.RoleUser
const RoleAssistant = shared.RoleAssistant
const RoleSystem = shared.RoleSystem
const SourceReplMainThread = shared.SourceReplMainThread
const SourceAgent = shared.SourceAgent
const SourceCompact = shared.SourceCompact
const SourceSessionMemory = shared.SourceSessionMemory
