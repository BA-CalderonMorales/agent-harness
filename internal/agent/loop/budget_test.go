package loop

import (
	"strings"
	"testing"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// TestBlockingLimitIncludesPromptOverhead is the over-budget repro: a
// 33k-character prompt plus tool schemas was invisible to the loop, so a
// request the provider counted at ~10k tokens looked comfortably under
// an 8k limit. The fixed prompt must be part of the comparison.
func TestBlockingLimitIncludesPromptOverhead(t *testing.T) {
	loop := NewLoop(nil)
	loop.Config.BlockingTokenLimit = 100

	msgs := []types.Message{{
		Role:    types.RoleUser,
		Content: []types.ContentBlock{types.TextBlock{Text: strings.Repeat("x", 300)}},
	}} // ~75 tokens

	if !loop.isAtBlockingLimit(&loopState{messages: msgs, promptTokens: 30}) {
		t.Fatal("75 message tokens + 30 prompt tokens must exceed a 100-token limit")
	}
	if loop.isAtBlockingLimit(&loopState{messages: msgs, promptTokens: 20}) {
		t.Fatal("75 message tokens + 20 prompt tokens must stay under a 100-token limit")
	}
	// A limit learned from a provider refusal replaces the configured one.
	if !loop.isAtBlockingLimit(&loopState{messages: msgs, promptTokens: 20, contextLimit: 90}) {
		t.Fatal("75 message tokens + 20 prompt tokens must exceed a learned 90-token limit")
	}
}
