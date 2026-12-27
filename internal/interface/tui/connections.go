package tui

import "github.com/BA-CalderonMorales/agent-harness/internal/core/config"

// IDs remain stable in saved settings; labels explain the connection to people.
func connectionLabel(provider string) string {
	switch provider {
	case "lemonade":
		return "Lemonade"
	case "flm":
		return "FastFlowLM (direct)"
	case "local":
		return "Custom local server"
	case "ollama":
		return "Ollama"
	case "openai":
		return "OpenAI"
	case "anthropic":
		return "Anthropic"
	case "openrouter":
		return "OpenRouter"
	case "fireworks":
		return "Fireworks"
	case "nvidia":
		return "NVIDIA"
	case "omniroute":
		return "Omniroute"
	default:
		return provider
	}
}

// Headings belong to the first option in a group, keeping cursor indices and
// keyboard navigation aligned with actual connections, including short panes.
func connectionItems(cursor int, descriptions bool) []modalItem {
	items := make([]modalItem, 0, len(loginProviders))
	for i, provider := range loginProviders {
		var lines []string
		local := config.IsLocalProvider(provider)
		if i == 0 || local != config.IsLocalProvider(loginProviders[i-1]) {
			heading := "Hosted inference"
			if local {
				heading = "On this computer"
			}
			lines = append(lines, HelpTitleStyle.Render(heading))
		}
		marker, style := IndicatorUnselected, HelpDimStyle
		if i == cursor {
			marker, style = IndicatorSelected, InfoStyle
		}
		lines = append(lines, style.Render(marker+connectionLabel(provider)))
		if descriptions || i == cursor {
			lines = append(lines, HelpDimStyle.Render("    "+providerBlurbs[provider]))
		}
		items = append(items, modalItem{lines: lines})
	}
	return items
}

// loginProviders are the selectable providers in the modal.
var loginProviders = []string{"lemonade", "ollama", "flm", "local", "openai", "anthropic", "openrouter", "fireworks", "nvidia", "omniroute"}

// LoginProviders returns the selectable provider IDs in display order.
// Hosts outside the terminal (the mobile server) reuse the same list so
// every surface offers the same connections.
func LoginProviders() []string {
	return append([]string(nil), loginProviders...)
}

// ConnectionLabel returns the display label for a provider ID.
func ConnectionLabel(provider string) string { return connectionLabel(provider) }

// ProviderBlurb returns the short explanation shown beside a provider.
func ProviderBlurb(provider string) string { return providerBlurbs[provider] }

// providerBlurbs give each provider a one-line "what is this / pick when"
// so the first-run user never faces a bare list (requirement #3).
var providerBlurbs = map[string]string{
	"lemonade":   "Local model manager with GPU, CPU and NPU backends. No API key.",
	"local":      "Your own OpenAI-compatible endpoint (default port 8080).",
	"openai":     "OpenAI hosted models (GPT-4o family) - needs an API key",
	"anthropic":  "Anthropic Claude models - needs an API key",
	"openrouter": "One key for many models across vendors",
	"ollama":     "Ollama on this machine - no API key needed",
	"flm":        "Direct flm serve (port 52625). For Lemonade choose Lemonade.",
	"fireworks":  "Fireworks fast hosted inference - needs an API key",
	"nvidia":     "NVIDIA NIM hosted models (nemotron family)",
	"omniroute":  "Omniroute: needs API key",
}
