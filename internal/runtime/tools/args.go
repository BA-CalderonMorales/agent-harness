package tools

import "encoding/json"

// GetString extracts a string value from a tool input map.
func GetString(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// GetNumber extracts a numeric value from a tool input map, accepting int,
// int64, float64, and json.Number.
func GetNumber(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}

	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		if err == nil {
			return f, true
		}
		if i, err := n.Int64(); err == nil {
			return float64(i), true
		}
	}

	return 0, false
}

// GetInt extracts an int value from a tool input map using GetNumber.
func GetInt(m map[string]any, key string) int {
	if n, ok := GetNumber(m, key); ok {
		return int(n)
	}
	return 0
}
