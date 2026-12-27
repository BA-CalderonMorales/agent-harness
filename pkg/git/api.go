// Package git preserves the public import path for existing clients.
package git

import (
	shared "github.com/BA-CalderonMorales/agent-harness/internal/pkg/git"
)

type Context = shared.Context

func GetContext() (*Context, error) { return shared.GetContext() }

func GetContextForDir(dir string) (*Context, error) { return shared.GetContextForDir(dir) }

func GetDiff() (string, error) { return shared.GetDiff() }

func FormatDiff() string { return shared.FormatDiff() }

func GetRelativePath(absPath string) (string, error) { return shared.GetRelativePath(absPath) }

func IsIgnored(path string) bool { return shared.IsIgnored(path) }

type Repo = shared.Repo

func NewRepo(path string) *Repo { return shared.NewRepo(path) }

func HasGhCLI() bool { return shared.HasGhCLI() }
