package builtin

import "github.com/BA-CalderonMorales/agent-harness/internal/runtime/tools"

func getString(m map[string]any, key string) string          { return tools.GetString(m, key) }
func getNumber(m map[string]any, key string) (float64, bool) { return tools.GetNumber(m, key) }
func getInt(m map[string]any, key string) int                { return tools.GetInt(m, key) }
