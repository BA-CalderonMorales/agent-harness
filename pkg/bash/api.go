// Package bash preserves the public import path for existing clients.
package bash

import (
	"context"
	shared "github.com/BA-CalderonMorales/agent-harness/internal/pkg/bash"
	"time"
)

type Result = shared.Result

func Run(ctx context.Context, cwd string, command string, timeout time.Duration) (Result, error) {
	return shared.Run(ctx, cwd, command, timeout)
}

func IsAvailable() bool { return shared.IsAvailable() }
