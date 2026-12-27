package builtin

import (
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools/builtin/ask"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools/builtin/bash"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools/builtin/web"
)

// Re-export subpackage tool definitions so callers register from builtin.
var (
	BashTool            = bash.BashTool
	WebFetchTool        = web.WebFetchTool
	WebSearchTool       = web.WebSearchTool
	AskUserQuestionTool = ask.AskUserQuestionTool
)
