// Package format preserves the public import path for existing clients.
package format

import (
	shared "github.com/BA-CalderonMorales/agent-harness/internal/pkg/format"
)

func HumanBytes(n int64) string { return shared.HumanBytes(n) }
