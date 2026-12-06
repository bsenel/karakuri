package handler

import (
	"encoding/json"
	"maps"
	"net/http"

	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/tools"
)

type HealthHandler struct {
	Providers *llm.Registry
	Tools     *tools.Registry
	Exporters *observability.ExporterRegistry
	// Details are further sections of the response, keyed by name.
	Details map[string]any
}

func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	body := map[string]any{
		"status":    "ok",
		"providers": h.Providers.All(),
		"adapters":  h.Tools.Status(), // [{slot, name, active}, ...]
		// The MCP slot appears in `adapters` like every other slot since
		// Phase 6, and again here with what only a server has: what it calls
		// itself, which revision it speaks, the tools this deployment allowed,
		// and the ones it refused. An allowlist with no visible other side reads
		// like the tool does not exist.
		"mcp":       h.Tools.MCPHealth(),
		"exporters": h.Exporters.Names(),
	}
	maps.Copy(body, h.Details)
	_ = json.NewEncoder(w).Encode(body)
}
