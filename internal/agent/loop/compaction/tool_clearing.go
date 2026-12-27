package compaction

import (
	"fmt"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/pkg/types"
)

const (
	// ToolClearingKeepRecent is how many of the newest tool results survive
	// untouched so active reasoning keeps its immediate working set.
	ToolClearingKeepRecent = 3

	// toolClearingMinChars avoids replacing tiny tool results whose
	// placeholder would save negligible tokens while losing quick context.
	toolClearingMinChars = 256

	// clearedResultPrefix marks results already replaced by clearing so
	// repeated passes are idempotent.
	clearedResultPrefix = "[Cleared "
)

// refetchableReadTools are read-only filesystem/search tools whose outputs can
// be reproduced on demand if the model needs them again. Aliases match
// findTool's alias resolution.
var refetchableReadTools = map[string]bool{
	"read":           true,
	"grep":           true,
	"glob":           true,
	"ls":             true,
	"list_directory": true,
	"ls_recursive":   true,
	"find":           true,
	"search_files":   true,
}

type toolCallMeta struct {
	name   string
	target string
	sig    string
}

// ClearStaleToolResults returns a copy of msgs where bulky, non-error results
// from older re-fetchable read tools are replaced with compact placeholders.
// The preceding ToolUseBlock records stay intact so the model knows what it
// already inspected and can re-fetch on demand. The newest keepRecent tool
// results across the transcript are left untouched.
func ClearStaleToolResults(msgs []types.Message, keepRecent int) ([]types.Message, int, []string) {
	if keepRecent < 0 {
		keepRecent = 0
	}

	calls := make(map[string]toolCallMeta)
	type resultLoc struct {
		msgIdx   int
		blockIdx int
	}
	var allResults []resultLoc

	for mi, msg := range msgs {
		for bi, block := range msg.Content {
			switch blk := block.(type) {
			case types.ToolUseBlock:
				if blk.ID != "" {
					calls[blk.ID] = toolCallMeta{
						name:   blk.Name,
						target: formatClearedToolTarget(blk.Name, blk.Input),
						sig:    ToolCallSignature(blk),
					}
				}
			case types.ToolResultBlock:
				allResults = append(allResults, resultLoc{msgIdx: mi, blockIdx: bi})
			}
		}
	}

	cutoff := len(allResults) - keepRecent
	if cutoff <= 0 {
		return msgs, 0, nil
	}

	// Mark eligible result locations strictly before the keepRecent tail.
	var out []types.Message
	clonedMsg := make(map[int]bool)
	cleared := 0
	var clearedSigs []string

	for _, loc := range allResults[:cutoff] {
		blk := msgs[loc.msgIdx].Content[loc.blockIdx].(types.ToolResultBlock)
		if blk.IsError || len(blk.Content) <= toolClearingMinChars || strings.HasPrefix(blk.Content, clearedResultPrefix) {
			continue
		}
		meta, ok := calls[blk.ToolUseID]
		if !ok || !refetchableReadTools[normalizedToolName(meta.name)] {
			continue
		}
		placeholder := formatClearedPlaceholder(meta, len(blk.Content))
		if len(placeholder) >= len(blk.Content) {
			continue
		}
		if out == nil {
			out = make([]types.Message, len(msgs))
			copy(out, msgs)
		}
		if !clonedMsg[loc.msgIdx] {
			blocks := make([]types.ContentBlock, len(out[loc.msgIdx].Content))
			copy(blocks, out[loc.msgIdx].Content)
			out[loc.msgIdx].Content = blocks
			clonedMsg[loc.msgIdx] = true
		}
		blk.Content = placeholder
		out[loc.msgIdx].Content[loc.blockIdx] = blk
		cleared++
		clearedSigs = append(clearedSigs, meta.sig)
	}

	if cleared == 0 {
		return msgs, 0, nil
	}
	return out, cleared, clearedSigs
}

func formatClearedPlaceholder(meta toolCallMeta, origChars int) string {
	if meta.target != "" {
		return fmt.Sprintf("%s%s result (%d chars) for %s — re-run %s if needed]", clearedResultPrefix, meta.name, origChars, meta.target, meta.name)
	}
	return fmt.Sprintf("%s%s result (%d chars) — re-run %s if needed]", clearedResultPrefix, meta.name, origChars, meta.name)
}

func normalizedToolName(name string) string {
	if name == "list_directory" {
		return "ls"
	}
	if name == "search_files" {
		return "find"
	}
	return name
}

func formatClearedToolTarget(name string, input map[string]any) string {
	if len(input) == 0 {
		return ""
	}
	var parts []string
	if fp, ok := input["file_path"].(string); ok && strings.TrimSpace(fp) != "" {
		parts = append(parts, strings.TrimSpace(fp))
	}
	if pat, ok := input["pattern"].(string); ok && strings.TrimSpace(pat) != "" {
		parts = append(parts, fmt.Sprintf("pattern=%q", strings.TrimSpace(pat)))
	}
	if p, ok := input["path"].(string); ok && strings.TrimSpace(p) != "" {
		parts = append(parts, strings.TrimSpace(p))
	}
	if len(parts) == 0 {
		return ""
	}
	target := strings.Join(parts, " in ")
	if len(target) > 120 {
		target = TruncateMiddle(target, 120)
	}
	return target
}

// DropClearedToolSignatures removes repetition-guard entries for calls whose
// results are re-fetchable reads, so a model can re-issue a read after clearing.
func DropClearedToolSignatures(executed map[string]int, clearedSigs []string) map[string]int {
	if len(executed) == 0 {
		return executed
	}
	if len(clearedSigs) == 0 {
		return executed
	}
	drop := make(map[string]bool, len(clearedSigs))
	for _, sig := range clearedSigs {
		drop[sig] = true
	}
	out := make(map[string]int, len(executed))
	for key, count := range executed {
		if drop[key] {
			continue
		}
		out[key] = count
	}
	return out
}
