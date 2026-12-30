package llm

import (
	"encoding/json"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
	"strings"
)

func (c *HTTPClient) buildPayload(req Request) ([]byte, error) {
	messages := make([]map[string]any, 0, len(req.Messages)+1)
	if req.SystemPrompt != "" {
		messages = append(messages, map[string]any{
			"role":    "system",
			"content": req.SystemPrompt,
		})
	}
	for _, m := range req.Messages {
		messages = append(messages, c.convertMessages(m)...)
	}
	messages = ensureWireUserQuery(messages, config.IsLocalProvider(c.Provider))

	toolsPayload := make([]map[string]any, 0, len(req.Tools))
	for _, t := range req.Tools {
		schema := t.InputSchema()
		if schema == nil && t.InputJSONSchema != nil {
			schema = t.InputJSONSchema
		}
		toolsPayload = append(toolsPayload, map[string]any{
			"type":     "function",
			"function": map[string]any{"name": t.Name, "description": t.Description, "parameters": schema},
		})
	}

	payload := map[string]any{
		"model":          req.Model,
		"messages":       messages,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature > 0 || req.TemperatureSet {
		payload["temperature"] = req.Temperature
	}
	if len(toolsPayload) > 0 {
		payload["tools"] = toolsPayload
	}
	c.applyReasoningParams(payload, req)

	return json.Marshal(payload)
}

// applyReasoningParams expresses the harness reasoning-effort profile in
// each provider's own documented vocabulary. The rule: a parameter is
// sent only where the provider's API documents it, and exactly one
// mechanism per provider. Providers without a documented knob (local
// gateways, ollama, fireworks) get nothing - an undocumented parameter
// is how the nvidia extra_body 400 shipped, and a lenient server gains
// nothing from a parameter it does not understand.
func (c *HTTPClient) applyReasoningParams(payload map[string]any, req Request) {
	switch c.Provider {
	case "nvidia":
		// NVIDIA's hosted API (additionalProperties: false) has no
		// reasoning_effort; thinking is budgeted by top-level
		// reasoning_budget plus chat_template_kwargs.enable_thinking.
		// extra_body is an OpenAI-SDK convention, never a raw body key.
		// reasoning_budget is a Nemotron-family knob — NVIDIA's other
		// models (deepseek, llama, qwen) validate strictly and 400 on
		// it ("Unsupported parameter(s)"), so it is gated by model
		// family. chat_template_kwargs is a vLLM template variable the
		// hosted models accept.
		if req.ReasoningEffort != "" && req.ReasoningEffort != "off" {
			if strings.Contains(strings.ToLower(req.Model), "nemotron") {
				payload["reasoning_budget"] = nvidiaReasoningBudget(req.ReasoningEffort)
			}
			payload["chat_template_kwargs"] = map[string]any{"enable_thinking": true}
		}
	case "anthropic":
		// Anthropic's messages API enables extended thinking via the
		// top-level thinking block; budget_tokens is the effort knob.
		if req.ReasoningEffort != "" && req.ReasoningEffort != "off" {
			payload["thinking"] = map[string]any{
				"type":          "enabled",
				"budget_tokens": anthropicReasoningBudget(req.ReasoningEffort),
			}
		}
	case "openai", "omniroute":
		// OpenAI-documented reasoning_effort (o-series and reasoning
		// models); Omniroute passes it through to models that support
		// it. Ignored when unset or off.
		switch req.ReasoningEffort {
		case "low", "medium", "high":
			payload["reasoning_effort"] = req.ReasoningEffort
		}
	case "openrouter":
		// OpenRouter normalizes effort into its own `reasoning` object;
		// `reasoning_effort` is not in the model's supported_parameters
		// and was silently dropped, leaving free reasoning models at
		// their default budget (the 45-second thinking phase).
		switch req.ReasoningEffort {
		case "low", "medium", "high":
			payload["reasoning"] = map[string]any{"effort": req.ReasoningEffort}
		}
	}
}

// nvidiaReasoningBudget maps the harness effort profiles to NVIDIA's
// reasoning_budget tokens (the free tier caps at 16384; the API accepts
// -1..32768).
func nvidiaReasoningBudget(effort string) int {
	switch effort {
	case "low":
		return 1024
	case "high":
		return 16384
	default:
		return 4096
	}
}

// anthropicReasoningBudget maps the harness effort profiles to Anthropic
// thinking budget_tokens (the API requires >= 1024).
func anthropicReasoningBudget(effort string) int {
	switch effort {
	case "low":
		return 2048
	case "high":
		return 16384
	default:
		return 4096
	}
}

func (c *HTTPClient) convertMessages(m types.Message) []map[string]any {
	// Tool result messages: OpenAI-compatible endpoints expect one
	// role:"tool" message per tool_call_id, and strict providers reject
	// completely empty tool_result content.
	var toolResults []types.ToolResultBlock
	var otherBlocks []types.ContentBlock
	for _, block := range m.Content {
		if tr, ok := block.(types.ToolResultBlock); ok {
			toolResults = append(toolResults, tr)
		} else {
			otherBlocks = append(otherBlocks, block)
		}
	}
	if len(toolResults) > 0 {
		out := make([]map[string]any, 0, len(toolResults)+1)
		for _, tr := range toolResults {
			content := tr.Content
			if content == "" {
				content = " "
			}
			out = append(out, map[string]any{
				"role":         "tool",
				"tool_call_id": tr.ToolUseID,
				"content":      content,
			})
		}
		if len(otherBlocks) > 0 {
			rest := m
			rest.Content = otherBlocks
			out = append(out, c.convertMessage(rest))
		}
		return out
	}
	return []map[string]any{c.convertMessage(m)}
}

func (c *HTTPClient) convertMessage(m types.Message) map[string]any {
	// Tool result messages: OpenAI uses role "tool" with tool_call_id
	if len(m.Content) == 1 {
		if tr, ok := m.Content[0].(types.ToolResultBlock); ok {
			content := tr.Content
			if content == "" {
				content = " "
			}
			return map[string]any{
				"role":         "tool",
				"tool_call_id": tr.ToolUseID,
				"content":      content,
			}
		}
	}

	// Assistant messages with tool calls: OpenAI uses top-level tool_calls array
	if m.Role == types.RoleAssistant {
		var toolCalls []map[string]any
		var textParts []string
		for _, block := range m.Content {
			switch v := block.(type) {
			case types.TextBlock:
				textParts = append(textParts, v.Text)
			case types.ToolUseBlock:
				input := v.Input
				if input == nil {
					input = map[string]any{}
				}
				inputJSON, err := json.Marshal(input)
				if err != nil {
					inputJSON = []byte("{}")
				}
				toolCalls = append(toolCalls, map[string]any{
					"id":   v.ID,
					"type": "function",
					"function": map[string]any{
						"name":      v.Name,
						"arguments": string(inputJSON),
					},
				})
			}
		}
		msg := map[string]any{"role": "assistant"}
		if len(textParts) > 0 {
			msg["content"] = strings.Join(textParts, "")
		} else {
			msg["content"] = nil
		}
		if len(toolCalls) > 0 {
			msg["tool_calls"] = toolCalls
		}
		return msg
	}

	// Default: user / system messages with standard content blocks
	role := string(m.Role)
	content := c.convertContent(m.Content)
	return map[string]any{"role": role, "content": content}
}

func (c *HTTPClient) convertContent(blocks []types.ContentBlock) any {
	if len(blocks) == 1 {
		if tb, ok := blocks[0].(types.TextBlock); ok {
			return tb.Text
		}
	}
	out := make([]map[string]any, 0, len(blocks))
	for _, b := range blocks {
		switch v := b.(type) {
		case types.TextBlock:
			out = append(out, map[string]any{"type": "text", "text": v.Text})
		case types.ThinkingBlock:
			out = append(out, map[string]any{
				"type":      "thinking",
				"thinking":  v.Thinking,
				"signature": v.Signature,
			})
		}
	}
	return out
}

// ensureWireUserQuery guards strict chat templates (e.g. Qwen3.5/FLM) that
// reject requests with no user-role query after compaction leaves only
// [system, system-summary, assistant(tool_call), tool] on the wire.
// It operates only on the outgoing payload slice without mutating session history.
func ensureWireUserQuery(messages []map[string]any, injectAnchor bool) []map[string]any {
	for _, m := range messages {
		if m["role"] == "user" && hasNonEmptyWireContent(m["content"]) {
			return messages
		}
	}
	out := make([]map[string]any, len(messages))
	copy(out, messages)
	for i, m := range out {
		if i > 0 && m["role"] == "system" && hasNonEmptyWireContent(m["content"]) {
			cloned := make(map[string]any, len(m))
			for k, v := range m {
				cloned[k] = v
			}
			cloned["role"] = "user"
			out[i] = cloned
			return out
		}
	}
	if !injectAnchor {
		return messages
	}
	anchor := map[string]any{
		"role":    "user",
		"content": "Continue from the summarized context above.",
	}
	if len(out) > 0 && out[0]["role"] == "system" {
		res := make([]map[string]any, 0, len(out)+1)
		res = append(res, out[0], anchor)
		res = append(res, out[1:]...)
		return res
	}
	return append([]map[string]any{anchor}, out...)
}

func hasNonEmptyWireContent(content any) bool {
	switch v := content.(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case []map[string]any:
		for _, part := range v {
			if t, ok := part["text"].(string); ok && strings.TrimSpace(t) != "" {
				return true
			}
		}
	}
	return false
}
