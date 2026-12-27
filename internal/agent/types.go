package agent

import (
	"sync"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/record"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"
	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// QueryParams configures a single agentic turn.
type QueryParams struct {
	Messages        []types.Message
	SystemPrompt    string
	UserContext     map[string]string
	SystemContext   map[string]string
	CanUseTool      tools.CanUseToolFn
	ToolUseContext  tools.Context
	FallbackModel   string
	QuerySource     types.QuerySource
	MaxOutputTokens int
	Temperature     float64
	// TemperatureSet marks Temperature as an explicit user choice so
	// 0.0 is sent rather than treated as unset.
	TemperatureSet  bool
	ReasoningEffort string
	MaxTurns        int
	// MaxToolCalls overrides the loop's default tool ceiling for this
	// query (the session-scoped /limit knob); 0 keeps the default.
	MaxToolCalls   int
	SkipCacheWrite bool
	// PromptTokens is the estimated fixed cost of this request (system
	// prompt plus tool schemas). The loop counts it against the context
	// budget; conversation messages alone understate the window.
	PromptTokens int
	// Record is the session's structured record. The loop keeps its own
	// copy current as messages are appended and compacts from it. The zero
	// Record means the loop folds one from Messages.
	Record record.Record
	// RecordCompaction turns on the record compaction lab. Off, the query
	// never seeds or applies the record and compaction asks the model for
	// its summary, as it did before the record existed.
	RecordCompaction bool
}

// TerminalReason explains why the query loop ended.
type TerminalReason string

const (
	TerminalReasonComplete      TerminalReason = "complete"
	TerminalReasonMaxTurns      TerminalReason = "max_turns"
	TerminalReasonBlockingLimit TerminalReason = "blocking_limit"
	TerminalReasonUserInterrupt TerminalReason = "user_interrupt"
	TerminalReasonError         TerminalReason = "error"
)

// Terminal is the final state of a query loop.
type Terminal struct {
	Reason  TerminalReason
	Message *types.Message
	Error   error
}

// QueryResult is the outcome of a complete query session.
type QueryResult struct {
	Messages []types.Message
	Terminal Terminal
}

// Loop implements the core agentic query loop.
type Loop struct {
	Client llm.Client
	Config LoopConfig
	mu     sync.Mutex

	// LastUsage carries the token usage reported by the provider for the
	// most recently completed turn. Read by the caller for cost tracking.
	LastUsage types.TokenUsage
}

// LoopConfig tunes loop behavior.
type LoopConfig struct {
	AutoCompactEnabled      bool
	StreamingToolExecution  bool
	MaxOutputTokensRecovery int
	DefaultMaxTurns         int
	MaxToolCalls            int
	MaxIdenticalToolUses    int
	BlockingTokenLimit      int
	// StreamIdleTimeout overrides the package-default idle watchdog
	// (maxStreamIdle). Local providers need multi-minute first-token
	// windows for CPU prompt eval; 0 keeps the package default.
	StreamIdleTimeout time.Duration
}

// DefaultLoopConfig returns sensible defaults.
func DefaultLoopConfig() LoopConfig {
	return LoopConfig{
		AutoCompactEnabled:      true,
		StreamingToolExecution:  true,
		MaxOutputTokensRecovery: 3,
		DefaultMaxTurns:         50,
		MaxToolCalls:            100,
		MaxIdenticalToolUses:    1,
		BlockingTokenLimit:      180000,
	}
}

// QueryChainTracking prevents infinite recursion.
type QueryChainTracking struct {
	ChainID string
	Depth   int
}

// State is mutable state carried between loop iterations.
type loopState struct {
	messages                     []types.Message
	toolUseContext               tools.Context
	maxOutputTokensRecoveryCount int
	reactiveCompactions          int
	maxOutputTokensOverride      int
	turnCount                    int
	toolCallCount                int
	// executedTools counts how many times each (tool, canonical-input)
	// signature has run across consecutive tool rounds. Intervening
	// rounds without that signature reset its count, allowing rechecks.
	executedTools map[string]int
	// One failed read may receive corrective feedback instead of ending the turn.
	repeatedReadRecoveryUsed bool
	// promptTokens is the fixed request cost from QueryParams, counted
	// against BlockingTokenLimit on every iteration.
	promptTokens int
	// record follows every message the loop appends. Compaction renders it
	// in place of a model-written summary.
	record record.Record
	// recordOff is set when the record compaction lab is off: the loop
	// neither seeds nor applies the record for this query.
	recordOff bool
	// contextLimit, when set, replaces BlockingTokenLimit for the rest of
	// the query. Recovery lowers it after the provider refuses a request
	// the configured window said would fit.
	contextLimit int
}

// Prominent token thresholds.
const (
	MaxOutputTokensRecoveryLimit = 3
	AssistantBlockingBudget      = 15 * time.Second
)
