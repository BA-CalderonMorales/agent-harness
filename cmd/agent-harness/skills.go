package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/skills"
)

// skillDirs returns the skill roots in precedence order.
func (app *App) skillDirs() []string {
	dirs := make([]string, 0, 3)
	dirs = append(dirs, filepath.Join(config.ConfigHome(), "skills"))
	if app.cwd != "" {
		dirs = append(dirs, filepath.Join(app.cwd, ".workspace", "skills"))
		dirs = append(dirs, filepath.Join(app.cwd, ".agent-harness", "skills"))
	}
	return dirs
}

// skillsStamp computes a cheap fingerprint of skill roots and SKILL.md
// metadata (mode, size, mtime) and verifies each file can be opened. It sets
// incomplete=true if any discovered SKILL.md is unreadable so incomplete
// results are never cached and permission changes invalidate immediately.
func skillsStamp(dirs []string) (string, bool) {
	var b strings.Builder
	incomplete := false
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			b.WriteString(dir)
			b.WriteString(":missing;")
			continue
		}
		fmt.Fprintf(&b, "%s:%o:%d;", dir, info.Mode().Perm(), info.ModTime().UnixNano())
		entries, err := os.ReadDir(dir)
		if err != nil {
			incomplete = true
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			p := filepath.Join(dir, entry.Name(), "SKILL.md")
			fi, err := os.Stat(p)
			if err != nil {
				continue
			}
			f, openErr := os.Open(p)
			if openErr != nil {
				incomplete = true
				fmt.Fprintf(&b, "%s:unreadable:%o;", entry.Name(), fi.Mode().Perm())
				continue
			}
			_ = f.Close()
			fmt.Fprintf(&b, "%s:%o:%d:%d;", entry.Name(), fi.Mode().Perm(), fi.Size(), fi.ModTime().UnixNano())
		}
	}
	return b.String(), incomplete
}

// loadSkills discovers the skills available to this session, reusing the
// cached registry when no skill root or SKILL.md changed on disk.
func (app *App) loadSkills() *skills.Registry {
	dirs := app.skillDirs()
	stamp, incomplete := skillsStamp(dirs)
	if !incomplete {
		app.skillsMu.Lock()
		if app.skillsCache != nil && app.skillsCacheStamp == stamp {
			reg := app.skillsCache
			app.skillsMu.Unlock()
			return reg
		}
		app.skillsMu.Unlock()
	}
	reg, err := skills.LoadFromDirs(dirs...)
	if err != nil {
		diag.Warnf("skills.load", "%v", err)
		return skills.NewRegistry()
	}
	app.skillsMu.Lock()
	if incomplete {
		app.skillsCache = nil
		app.skillsCacheStamp = ""
	} else {
		app.skillsCache = reg
		app.skillsCacheStamp = stamp
	}
	app.skillsMu.Unlock()
	return reg
}

// loadSkillPrompts renders the discovered skills as prompt blocks.
func (app *App) loadSkillPrompts() []string {
	reg := app.loadSkills()
	all := reg.All()
	if len(all) == 0 {
		return nil
	}
	prompts := make([]string, 0, len(all))
	for _, skill := range all {
		prompts = append(prompts, skill.FormatPrompt())
	}
	return prompts
}

const (
	skillContextShare    = 5
	unknownWindowCharCap = 16000 // ~4k tokens when context window is unknown
)

// loadSkillPromptsForContext renders the skill blocks the request can afford.
// Small windows and unknown windows with large skill sets receive a compact
// catalog (name, summary, SKILL.md path) so the agent reads bodies on demand.
func (app *App) loadSkillPromptsForContext(contextTokens int) []string {
	all := app.loadSkills().All()
	if len(all) == 0 {
		return nil
	}

	full := make([]string, 0, len(all))
	fullChars := 0
	for _, skill := range all {
		block := skill.FormatPrompt()
		full = append(full, block)
		fullChars += len(block)
	}

	if contextTokens <= 0 {
		// Chat mode has no file-reading tools, so omitting bodies leaves the
		// model unable to follow a compact catalog.
		if app.agentMode == AgentModeChat || fullChars <= unknownWindowCharCap {
			return full
		}
		return []string{compactSkillCatalog(all, 0)}
	}
	if fullChars <= contextTokens*4/skillContextShare {
		return full
	}
	return []string{compactSkillCatalog(all, contextTokens)}
}

func compactSkillCatalog(all []skills.Skill, contextTokens int) string {
	var b strings.Builder
	if contextTokens > 0 {
		fmt.Fprintf(&b, "\n\nSkills are installed, but their full instructions are omitted to fit the %d-token context window. Read a skill's SKILL.md when it applies:\n", contextTokens)
	} else {
		b.WriteString("\n\nSkills are installed, but their full instructions are omitted by default because this model's context window is unknown. Read a skill's SKILL.md when it applies:\n")
	}
	for _, skill := range all {
		fmt.Fprintf(&b, "- %s — %s\n  %s\n", skill.Name, skillSummary(skill.Content), filepath.Join(skill.Path, "SKILL.md"))
	}
	return b.String()
}

func skillSummary(content string) string {
	lines := strings.Split(content, "\n")
	inFrontmatter := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if i == 0 && trimmed == "---" {
			inFrontmatter = true
			continue
		}
		if inFrontmatter {
			if trimmed == "---" {
				break
			}
			if strings.HasPrefix(strings.ToLower(trimmed), "description:") {
				return trimSkillSummary(strings.TrimSpace(trimmed[len("description:"):]))
			}
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ">") || trimmed == "---" {
			continue
		}
		return trimSkillSummary(strings.TrimPrefix(trimmed, "- "))
	}
	return "installed skill"
}

func trimSkillSummary(summary string) string {
	const limit = 220
	if len(summary) <= limit {
		return summary
	}
	return strings.TrimSpace(summary[:limit]) + "…"
}
