package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"io"
	"sort"
	"strings"
)

// maxSSELineBytes bounds any single SSE line so a broken server emitting a
// stream without newlines cannot grow memory without limit.
const maxSSELineBytes = 4 << 20

// readBoundedLine reads through the next '\n' (or EOF) while capping the
// buffered line length at limit bytes.
func readBoundedLine(r *bufio.Reader, limit int) (string, error) {
	var buf bytes.Buffer
	for {
		frag, err := r.ReadSlice('\n')
		if buf.Len()+len(frag) > limit {
			return "", fmt.Errorf("SSE line exceeds %d bytes", limit)
		}
		buf.Write(frag)
		if err == bufio.ErrBufferFull {
			continue
		}
		return buf.String(), err
	}
}

func (c *HTTPClient) readSSE(ctx context.Context, body io.ReadCloser, out chan<- types.LLMEvent) {
	defer close(out)
	defer func() { _ = body.Close() }()

	readFinished := make(chan struct{})
	defer close(readFinished)
	go func() {
		select {
		case <-ctx.Done():
			_ = body.Close()
		case <-readFinished:
		}
	}()

	type toolCallDelta struct {
		Index    *int   `json:"index"`
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	type streamChoice struct {
		Delta struct {
			Content string `json:"content"`
			// OpenRouter normalizes reasoning to "reasoning"; vLLM and
			// other OpenAI-compatible servers use "reasoning_content".
			// Supporting only the latter left OpenRouter thinking models
			// silent for the whole reasoning phase, then dumping the
			// answer at once when content began.
			Reasoning        string          `json:"reasoning"`
			ReasoningContent string          `json:"reasoning_content"`
			ToolCalls        []toolCallDelta `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	}
	type streamUsage struct {
		PromptTokens     int     `json:"prompt_tokens"`
		CompletionTokens int     `json:"completion_tokens"`
		DecodingSpeedTPS float64 `json:"decoding_speed_tps"`
		DecodingDuration float64 `json:"decoding_duration"`
		PromptDetails    struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
	}
	type streamTimings struct {
		PredictedPerSecond float64 `json:"predicted_per_second"`
	}
	type streamChunk struct {
		ID      string         `json:"id"`
		Model   string         `json:"model"`
		Choices []streamChoice `json:"choices"`
		Usage   *streamUsage   `json:"usage"`
		Timings *streamTimings `json:"timings"`
		// OpenRouter reports a mid-stream rate limit as an error object
		// plus finish_reason "error", after the HTTP 200 was already
		// sent. Ignoring it turned a rate limit into an empty response.
		Error json.RawMessage `json:"error"`
	}
	type accumulatedToolCall struct {
		id        string
		name      strings.Builder
		arguments strings.Builder
	}

	const (
		maxStreamedToolCalls     = 128
		maxStreamedToolNameBytes = 512
		maxStreamedArguments     = 1 << 20
	)

	reader := bufio.NewReader(body)
	var currentMessageID string
	var model string
	var finishReason string
	var usage types.TokenUsage
	toolCalls := make(map[int]*accumulatedToolCall)

	emit := func(event types.LLMEvent) bool {
		select {
		case out <- event:
			return true
		case <-ctx.Done():
			return false
		}
	}
	emitContextError := func() {
		select {
		case out <- types.LLMError{Error: ctx.Err()}:
		default:
		}
	}
	finalize := func() error {
		if currentMessageID == "" && finishReason == "" && len(toolCalls) == 0 {
			return nil
		}
		if finishReason == "" {
			return fmt.Errorf("SSE stream ended without a finish reason")
		}

		indices := make([]int, 0, len(toolCalls))
		for index := range toolCalls {
			indices = append(indices, index)
		}
		sort.Ints(indices)

		completed := make([]types.LLMToolUseDelta, 0, len(indices))
		for _, index := range indices {
			call := toolCalls[index]
			if call.id == "" {
				return fmt.Errorf("tool call index %d is missing a stable ID", index)
			}
			name := call.name.String()
			if name == "" {
				return fmt.Errorf("tool call index %d (%s) is missing a function name", index, call.id)
			}

			rawArguments := call.arguments.String()
			if rawArguments == "" {
				rawArguments = "{}"
			}
			var object map[string]any
			if err := json.Unmarshal([]byte(rawArguments), &object); err != nil {
				return fmt.Errorf("tool call index %d (%s) has invalid arguments JSON: %w", index, call.id, err)
			}
			if object == nil {
				return fmt.Errorf("tool call index %d (%s) has invalid arguments JSON: expected an object", index, call.id)
			}

			completed = append(completed, types.LLMToolUseDelta{
				ID:    call.id,
				Name:  name,
				Delta: rawArguments,
			})
		}

		for _, event := range completed {
			if !emit(event) {
				return ctx.Err()
			}
		}
		if !emit(types.LLMMessageStop{
			StopReason: finishReason,
			Model:      model,
			Usage:      usage,
		}) {
			return ctx.Err()
		}
		return nil
	}
	fail := func(err error) {
		if err == nil {
			return
		}
		if ctx.Err() != nil {
			emitContextError()
			return
		}
		_ = emit(types.LLMError{Error: err})
	}

	for {
		if ctx.Err() != nil {
			emitContextError()
			return
		}

		line, err := readBoundedLine(reader, maxSSELineBytes)
		if len(line) > 0 {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
				if data == "[DONE]" {
					if finalErr := finalize(); finalErr != nil {
						fail(finalErr)
					}
					return
				}

				var chunk streamChunk
				if unmarshalErr := json.Unmarshal([]byte(data), &chunk); unmarshalErr != nil {
					fail(fmt.Errorf("invalid SSE JSON: %w", unmarshalErr))
					return
				}

				if chunk.ID != "" {
					if currentMessageID == "" {
						currentMessageID = chunk.ID
						if !emit(types.LLMMessageStart{ID: chunk.ID}) {
							emitContextError()
							return
						}
					} else if chunk.ID != currentMessageID {
						fail(fmt.Errorf("SSE message ID changed from %q to %q", currentMessageID, chunk.ID))
						return
					}
				}
				if chunk.Model != "" {
					model = chunk.Model
				}
				if chunk.Usage != nil {
					usage.InputTokens = chunk.Usage.PromptTokens
					usage.OutputTokens = chunk.Usage.CompletionTokens
					usage.CacheReadInputTokens = chunk.Usage.PromptDetails.CachedTokens
					if chunk.Usage.DecodingSpeedTPS > 0 {
						usage.DecodeTPS = chunk.Usage.DecodingSpeedTPS
					} else if chunk.Usage.CompletionTokens > 0 && chunk.Usage.DecodingDuration > 0 {
						usage.DecodeTPS = float64(chunk.Usage.CompletionTokens) / chunk.Usage.DecodingDuration
					}
				}
				if chunk.Timings != nil && chunk.Timings.PredictedPerSecond > 0 && usage.DecodeTPS == 0 {
					usage.DecodeTPS = chunk.Timings.PredictedPerSecond
				}

				if len(chunk.Choices) > 0 {
					choice := chunk.Choices[0]
					reasoning := choice.Delta.Reasoning
					if reasoning == "" {
						reasoning = choice.Delta.ReasoningContent
					}
					if reasoning != "" {
						// One reasoning event per chunk: a provider that echoes
						// both field names must not double the preview.
						if !emit(types.LLMReasoningDelta{Delta: reasoning}) {
							emitContextError()
							return
						}
					}
					if choice.Delta.Content != "" {
						if !emit(types.LLMTextDelta{Delta: choice.Delta.Content}) {
							emitContextError()
							return
						}
					}

					for _, delta := range choice.Delta.ToolCalls {
						if delta.Index == nil || *delta.Index < 0 {
							fail(fmt.Errorf("tool call delta is missing a valid index"))
							return
						}
						index := *delta.Index
						call, ok := toolCalls[index]
						if !ok {
							if len(toolCalls) >= maxStreamedToolCalls {
								fail(fmt.Errorf("too many streamed tool calls: limit is %d", maxStreamedToolCalls))
								return
							}
							call = &accumulatedToolCall{}
							toolCalls[index] = call
						}

						if delta.ID != "" {
							if call.id != "" && call.id != delta.ID {
								fail(fmt.Errorf("tool call index %d changed ID from %q to %q", index, call.id, delta.ID))
								return
							}
							call.id = delta.ID
						}
						if delta.Function.Name != "" && delta.Function.Name != call.name.String() {
							if call.name.Len()+len(delta.Function.Name) > maxStreamedToolNameBytes {
								fail(fmt.Errorf("tool call index %d function name exceeds %d bytes", index, maxStreamedToolNameBytes))
								return
							}
							call.name.WriteString(delta.Function.Name)
						}
						if delta.Function.Arguments != "" {
							if call.arguments.Len()+len(delta.Function.Arguments) > maxStreamedArguments {
								fail(fmt.Errorf("tool call index %d arguments exceed %d bytes", index, maxStreamedArguments))
								return
							}
							call.arguments.WriteString(delta.Function.Arguments)
						}
					}

					if choice.FinishReason != nil && *choice.FinishReason != "" {
						if finishReason != "" && finishReason != *choice.FinishReason {
							fail(fmt.Errorf("SSE finish reason changed from %q to %q", finishReason, *choice.FinishReason))
							return
						}
						finishReason = *choice.FinishReason
					}
				}

				// A mid-stream provider error arrives after any content in
				// the same chunk; emit that content, then fail with the
				// provider's own classification.
				if streamErr := parseStreamError(chunk.Error); streamErr != nil {
					fail(streamErr)
					return
				}
				if finishReason == "error" {
					fail(fmt.Errorf("provider reported an error mid-stream (finish_reason=error)"))
					return
				}
			}
		}

		if err != nil {
			if ctx.Err() != nil {
				emitContextError()
				return
			}
			if err == io.EOF {
				if finalErr := finalize(); finalErr != nil {
					fail(finalErr)
				}
				return
			}
			fail(fmt.Errorf("SSE read failed: %w", err))
			return
		}
	}
}
