package main

import (
	"net/http"
	"sort"
	"time"

	"github.com/BA-CalderonMorales/agent-harness/internal/core/config"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/diag"
	"github.com/BA-CalderonMorales/agent-harness/internal/core/hardware"
	"github.com/BA-CalderonMorales/agent-harness/internal/interface/tui"
	"github.com/BA-CalderonMorales/agent-harness/internal/runtime/llm"
)

// getModelItems returns available models for TUI, ranked by hardware fit for local providers.
func (app *App) getModelItems() []tui.ModelItem {
	provider := app.config.Provider
	if provider == "" {
		provider = config.DefaultProvider
	}

	items := getModelsForProvider(provider, app.session.Model)
	if !config.IsLocalProvider(provider) || len(items) == 0 {
		return items
	}
	hw := hardware.Detect()
	type scored struct {
		item  tui.ModelItem
		score int
	}
	ranked := make([]scored, len(items))
	for i, it := range items {
		fit := hardware.EvaluateModelFit(hw, provider, it.ID)
		it.FitBadge = fit.Badge
		ranked[i] = scored{item: it, score: fit.Score}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		return ranked[i].score > ranked[j].score
	})
	out := make([]tui.ModelItem, len(ranked))
	for i, r := range ranked {
		out[i] = r.item
	}
	return out
}

// applyCatalogContext syncs config.ContextLength with the catalog budget for
// the selected model, so the context bar and loop limits match the model's
// real window. Models unknown to the catalog keep the current setting.
func applyCatalogContext(cfg *config.LayeredConfig, model string) {
	for _, item := range getModelsForProvider(cfg.Provider, model) {
		if item.ID == model && item.ContextLen > 0 {
			cfg.ContextLength = item.ContextLen
			return
		}
	}
}

// discoveryClient returns a copy of the active client with a short
// discovery timeout. Model discovery must never inherit the inference
// timeout: a local client waits up to 45 minutes, and a model switch
// would freeze the UI behind a dead endpoint.
func (app *App) discoveryClient() (*llm.HTTPClient, bool) {
	c, ok := app.client.(*llm.HTTPClient)
	if !ok || c == nil {
		return nil, false
	}
	discovery := *c
	httpClient := http.Client{}
	if c.HTTPClient != nil {
		httpClient = *c.HTTPClient
	}
	httpClient.Timeout = 3 * time.Second
	discovery.HTTPClient = &httpClient
	return &discovery, true
}

// modelContextLength returns the context window advertised for model by the
// live provider or static catalog, or 0 when neither specifies a window.
func (app *App) modelContextLength(model string) int {
	if model == "" {
		return 0
	}
	if discovery, ok := app.discoveryClient(); ok {
		if infos, err := discovery.ListModelsDetailed(); err == nil {
			for _, info := range infos {
				if info.ID == model && info.ContextLength > 0 {
					return info.ContextLength
				}
			}
		}
	}
	provider := ""
	if app.config != nil {
		provider = app.config.Provider
	}
	for _, item := range getModelsForProvider(provider, model) {
		if item.ID == model && item.ContextLen > 0 {
			return item.ContextLen
		}
	}
	for _, p := range []string{"openrouter", "openai", "anthropic", "fireworks", "nvidia", "omniroute", "ollama", "flm", "lemonade", "local"} {
		if p == provider {
			continue
		}
		for _, item := range getModelsForProvider(p, model) {
			if item.ID == model && item.ContextLen > 0 {
				return item.ContextLen
			}
		}
	}
	return 0
}

// applyModelContext sets config.ContextLength from the provider's own
// advertised context_length for the model, falling back to the static
// catalog when the live list is unreachable or silent. The catalog is
// the honest offline default; the live value wins whenever the endpoint
// states one, so the context bar never shows a smaller window than the
// model actually has. OpenRouter's free models are the common case: they
// are not in the curated catalog, so an offline-only lookup left a model
// with a 1M window running (and compacting) at the local 8k default.
func (app *App) applyModelContext(model string) {
	if discovery, ok := app.discoveryClient(); ok {
		if infos, err := discovery.ListModelsDetailed(); err == nil {
			for _, info := range infos {
				if info.ID == model && info.ContextLength > 0 {
					app.config.ContextLength = info.ContextLength
					return
				}
			}
		}
	}
	applyCatalogContext(app.config, model)
}

// applyDiscoveredModelContext lands a background discovery result on
// the event loop. It refuses stale results (provider/model switched) and
// never mutates the budget while a turn is streaming. Persisting the
// value is what makes the next boot honest: without it an existing
// install kept the old 8k local default forever because the curated
// catalog does not know most live hosted model IDs.
func (app *App) applyDiscoveredModelContext(tuiApp *tui.App, provider, model string, contextLength int) {
	if app == nil || app.config == nil || app.session == nil || contextLength <= 0 {
		return
	}
	if provider != app.config.Provider || model != app.session.Model {
		return
	}
	if tuiApp != nil && tuiApp.TurnInFlight() {
		return
	}
	if app.config.ContextLength == contextLength {
		return
	}
	app.config.ContextLength = contextLength
	app.syncLoopConfig(app.loop)
	diag.Infof("model.context", "%s context window: %d tokens (provider-advertised)", model, contextLength)
	app.refreshTelemetry(tuiApp)
	app.commitConfigChange()
}

// ensureModelFitsProvider resets a model that cannot exist on the
// active provider to that provider's default. A provider switch (env
// override, saved config) strands the old model otherwise: the mode
// line read "glm-5p3-flash · local" — a Fireworks model pointed at a
// local server.
//
// A model the static catalog knows always fits, so the common case stays
// offline and deterministic. Otherwise the check defers to the live
// /v1/models list: the catalog is a curated snapshot of a provider's
// serving list, not that list's full extent, so a model the live picker
// offers (or the user types) is legitimate even when the snapshot omits
// it. Absence from the snapshot is not evidence. An unreachable or silent
// endpoint keeps the current model — no evidence, no reset — which is the
// rule local providers have always followed and hosted ones now share.
// Returns the previous model when a reset happened.
func (app *App) ensureModelFitsProvider(cfg *config.LayeredConfig, sessionModel string) (string, bool) {
	if cfg == nil {
		return "", false
	}
	model := cfg.Model
	if model == "" && sessionModel != "" {
		model = sessionModel
	}
	if model == "" {
		return "", false
	}

	// A model the curated catalog knows always fits — no probe needed, and
	// the decision stays offline for the common case.
	if !config.IsLocalProvider(cfg.Provider) {
		for _, item := range getModelsForProvider(cfg.Provider, model) {
			if item.ID == model {
				return "", false
			}
		}
	}

	// Not in the catalog (or a local provider, whose catalog is only a
	// convenience list). Absence from the snapshot is not evidence the
	// model is wrong: a model chosen from the live picker, or typed, is
	// legitimate. Reset only when the endpoint is reachable and positively
	// omits the model; silence keeps it — the "no evidence, no reset" rule.
	if !app.providerOmitsModel(model) {
		return "", false
	}

	previous := model
	cfg.Model = config.DefaultModelForProvider(cfg.Provider)
	if cfg.Model == previous {
		return "", false
	}
	return previous, true
}

// providerOmitsModel reports whether the live provider endpoint is
// reachable and, from its own model list, positively does not serve
// model. A silent, empty, or unreachable list returns false so a model is
// never reset without evidence; non-HTTP clients (and tests) return false
// for the same reason.
func (app *App) providerOmitsModel(model string) bool {
	// This runs on the boot path before the first paint. Use the bounded
	// discovery client: the inference timeout is minutes (and 45 minutes
	// for a local server), so inheriting it here could freeze startup
	// behind an endpoint that accepted the connection and went quiet.
	c, ok := app.discoveryClient()
	if !ok || c == nil {
		return false
	}
	infos, err := c.ListModelsDetailed()
	if err != nil || len(infos) == 0 {
		return false
	}
	for _, info := range infos {
		if info.ID == model {
			return false
		}
	}
	return true
}

// getModelsForProvider returns models appropriate for the provider.
func getModelsForProvider(provider, currentModel string) []tui.ModelItem {
	switch provider {
	case "openai":
		return []tui.ModelItem{
			{ID: "gpt-4o", Name: "GPT-4o", Provider: "openai", ContextLen: 128000, IsDefault: currentModel == "gpt-4o"},
			{ID: "gpt-4o-mini", Name: "GPT-4o Mini", Provider: "openai", ContextLen: 128000, IsDefault: currentModel == "gpt-4o-mini"},
			{ID: "gpt-4-turbo", Name: "GPT-4 Turbo", Provider: "openai", ContextLen: 128000, IsDefault: currentModel == "gpt-4-turbo"},
		}
	case "anthropic":
		return []tui.ModelItem{
			{ID: "claude-3-5-sonnet-20241022", Name: "Claude 3.5 Sonnet", Provider: "anthropic", ContextLen: 200000, IsDefault: currentModel == "claude-3-5-sonnet-20241022"},
			{ID: "claude-3-opus-20240229", Name: "Claude 3 Opus", Provider: "anthropic", ContextLen: 200000, IsDefault: currentModel == "claude-3-opus-20240229"},
		}
	case "ollama":
		return []tui.ModelItem{
			{ID: "gemma4:2b", Name: "Gemma 4 E2B (Fast)", Provider: "ollama", ContextLen: 128000, IsDefault: currentModel == "gemma4:2b"},
			{ID: "llama3.2:3b", Name: "Llama 3.2 3B", Provider: "ollama", ContextLen: 128000, IsDefault: currentModel == "llama3.2:3b"},
		}
	case "lemonade":
		return []tui.ModelItem{{ID: config.DefaultLemonadeModel, Name: "Gemma 4 12B (FLM)", Provider: "lemonade", ContextLen: config.DefaultContextLength, IsDefault: currentModel == config.DefaultLemonadeModel}}
	case "flm":
		return []tui.ModelItem{
			{ID: "llama3.2:3b", Name: "Llama 3.2 3B", Provider: "flm", ContextLen: 131072, IsDefault: currentModel == "llama3.2:3b"},
			{ID: "qwen3.5:4b", Name: "Qwen 3.5 4B", Provider: "flm", ContextLen: 131072, IsDefault: currentModel == "qwen3.5:4b"},
			{ID: "gpt-oss:20b", Name: "GPT-OSS 20B", Provider: "flm", ContextLen: 131072, IsDefault: currentModel == "gpt-oss:20b"},
			{ID: "gemma3:4b", Name: "Gemma 3 4B (Vision)", Provider: "flm", ContextLen: 131072, IsDefault: currentModel == "gemma3:4b"},
		}
	case "nvidia":
		return []tui.ModelItem{
			{ID: "nvidia/nemotron-3.5-lightning-30b-a3b", Name: "Nemotron 3.5 Lightning 30B (thinking)", Provider: "nvidia", ContextLen: 128000, IsDefault: currentModel == "nvidia/nemotron-3.5-lightning-30b-a3b"},
			{ID: "nvidia/nemotron-3-super-120b-a12b", Name: "Nemotron 3 Super 120B", Provider: "nvidia", ContextLen: 128000, IsDefault: currentModel == "nvidia/nemotron-3-super-120b-a12b"},
			{ID: "nvidia/llama-3.1-nemotron-ultra-253b-v1", Name: "Llama Nemotron Ultra 253B", Provider: "nvidia", ContextLen: 128000, IsDefault: currentModel == "nvidia/llama-3.1-nemotron-ultra-253b-v1"},
		}
	case "local":
		return []tui.ModelItem{
			{ID: config.DefaultModel, Name: "Ornith 1.0 9B GGUF", Provider: "local", ContextLen: config.DefaultContextLength, IsDefault: currentModel == config.DefaultModel},
			{ID: "local-model", Name: "OpenAI-compatible local model", Provider: "local", ContextLen: config.DefaultContextLength, IsDefault: currentModel == "local-model"},
		}
	case "fireworks":
		// Context values audited against the live /v1/models response
		// (2026-09): glm-5p3-flash and glm-5p3 advertise context_length
		// 1048576 — the old 131072 entries understated the window 8x
		// and starved the context bar. llama-v3p3-70b-instruct and
		// mixtral-8x22b-instruct no longer appear in the live serving
		// list; dead entries that 404 on selection were dropped.
		return []tui.ModelItem{
			{ID: "accounts/fireworks/models/glm-5p3-flash", Name: "GLM 5.3 Flash", Provider: "fireworks", ContextLen: 1048576, IsDefault: currentModel == "accounts/fireworks/models/glm-5p3-flash"},
			{ID: "accounts/fireworks/models/glm-5p3", Name: "GLM 5.3", Provider: "fireworks", ContextLen: 1048576, IsDefault: currentModel == "accounts/fireworks/models/glm-5p3"},
			{ID: "accounts/fireworks/models/deepseek-v4-flash-0731", Name: "DeepSeek V4 Flash", Provider: "fireworks", ContextLen: 1048576, IsDefault: currentModel == "accounts/fireworks/models/deepseek-v4-flash-0731"},
		}
	case "omniroute":
		// Omniroute (api.cheaperinference.com) serves an OpenAI-compatible
		// chat/completions endpoint with model IDs passed through verbatim
		// (e.g. "gemini-3.7-flash"). The catalog is the offline fallback;
		// the live /v1/models list wins whenever it is reachable.
		return []tui.ModelItem{
			{ID: "gemini-3.7-flash", Name: "Gemini 3.7 Flash", Provider: "omniroute", ContextLen: 1048576, IsDefault: currentModel == "gemini-3.7-flash"},
		}
	default:
		return []tui.ModelItem{
			{ID: "nvidia/nemotron-3-super-120b-a12b:free", Name: "Nemotron 3 Super 120B (free)", Provider: "openrouter", ContextLen: 128000, IsDefault: currentModel == "nvidia/nemotron-3-super-120b-a12b:free"},
			{ID: "anthropic/claude-3.5-sonnet", Name: "Claude 3.5 Sonnet", Provider: "openrouter", ContextLen: 200000, IsDefault: currentModel == "anthropic/claude-3.5-sonnet"},
			{ID: "openai/gpt-4o", Name: "GPT-4o", Provider: "openrouter", ContextLen: 128000, IsDefault: currentModel == "openai/gpt-4o"},
		}
	}
}

// getProjectInfo returns project metadata for the home dashboard.
