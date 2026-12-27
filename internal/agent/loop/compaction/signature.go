package compaction

import (
	"encoding/json"
	"fmt"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

// ToolCallSignature canonicalizes a tool use for loop detection: name plus
// the JSON of the input (Go serializes map keys deterministically).
func ToolCallSignature(tu types.ToolUseBlock) string {
	in, err := json.Marshal(tu.Input)
	if err != nil {
		in = []byte(fmt.Sprintf("%v", tu.Input))
	}
	return tu.Name + "|" + string(in)
}
