package handler

import (
	"encoding/json"
	"maps"
	"net/http"

	"github.com/bsenel/karakuri/internal/platform/llm"
	"github.com/bsenel/karakuri/internal/platform/observability"
	"github.com/bsenel/karakuri/internal/platform/tools"
	"github.com/bsenel/karakuri/internal/version"
)

type HealthHandler struct {
	Providers *llm.Registry
	Tools     *tools.Registry
	Exporters *observability.ExporterRegistry
	// Sections are further parts of the details response, keyed by name.
	Sections map[string]any
}

// ServeHTTP is the public probe: without a login it says only that the server is
// up, so an anonymous caller learns nothing about what runs behind it.
func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
}

// Details describes what the server runs with, for a logged-in caller.
func (h *HealthHandler) Details(w http.ResponseWriter, _ *http.Request) {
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
		"version":   version.Version,
	}
	maps.Copy(body, h.Sections)
	_ = json.NewEncoder(w).Encode(body)
}
