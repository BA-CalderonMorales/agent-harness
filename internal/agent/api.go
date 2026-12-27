// Package agent provides the entry point for callers that run a complete
// turn. Lifecycle, recovery and token budget rules live in the loop package.
package agent

import (
	"github.com/BA-CalderonMorales/agent-harness/internal/agent/loop"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

type Loop = loop.Loop
type QueryParams = loop.QueryParams

func NewLoop(client llm.Client) *Loop { return loop.NewLoop(client) }
