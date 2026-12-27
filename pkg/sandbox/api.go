// Package sandbox preserves the public import path for existing clients.
package sandbox

import (
	shared "github.com/BA-CalderonMorales/agent-harness/internal/pkg/sandbox"
)

type Config = shared.Config

func IsPathAllowed(path string, cfg Config) bool { return shared.IsPathAllowed(path, cfg) }

func IsDangerousCommand(cmd string) bool { return shared.IsDangerousCommand(cmd) }
