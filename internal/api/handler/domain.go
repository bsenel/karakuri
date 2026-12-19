package handler

import (
	"context"
	"crypto/rand"
	"net/http"
	"strings"
	"time"

	"github.com/bsenel/karakuri/internal/conformance"
	"github.com/bsenel/karakuri/internal/core/capability"
	"github.com/bsenel/karakuri/internal/core/domain"
	"github.com/go-chi/chi/v5"
)

type DomainHandler struct {
	Domains      *domain.Registry
	Capabilities *capability.Registry
	// Servers finds the server of a pack the gateway serves (Phase 39 step 7).
	Servers PackServers
}

// PackServers is where Conformance reaches a pack's server.
type PackServers interface {
	Server(packID string) (domain.PackServer, bool)
}

type domainInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
}

func (h *DomainHandler) List(w http.ResponseWriter, _ *http.Request) {
	packs := h.Domains.List()
	out := make([]domainInfo, len(packs))
	for i, p := range packs {
		out[i] = domainInfo{ID: p.ID(), Name: p.Name(), Version: p.Version(), Description: p.Description()}
	}
	writeJSON(w, out)
}

func (h *DomainHandler) ListCapabilities(w http.ResponseWriter, r *http.Request) {
	dom := r.URL.Query().Get("domain")
	if dom != "" {
		writeJSON(w, h.Capabilities.ListByDomain(dom))
		return
	}
	writeJSON(w, h.Capabilities.List())
}

// serverSuiteTimeout bounds the server suite of one request: its calls go to
// the pack's server directly, which the gateway's call timeout does not bound.
const serverSuiteTimeout = 30 * time.Second

// Conformance runs the conformance suite against the named domain pack and
// returns the results. For a pack the gateway serves, the results of the server
// suite follow (Phase 39 step 7).
func (h *DomainHandler) Conformance(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	pack, ok := h.Domains.Get(id)
	if !ok {
		http.Error(w, `{"error":"domain not found"}`, http.StatusNotFound)
		return
	}
	results := conformance.New().Run(r.Context(), pack)
	if h.Servers != nil {
		if server, served := h.Servers.Server(id); served {
			ctx, cancel := context.WithTimeout(r.Context(), serverSuiteTimeout)
			defer cancel()
			results = append(results, conformance.RunServer(ctx, server, liveProbe(pack))...)
		}
	}
	writeJSON(w, results)
}

// liveProbe is what the server suite may be told about a live deployment. Its
// identifiers are new on every request, so a lifecycle signal ends no real
// work. It holds no credential, plants no secret and names no tool that acts,
// so the checks that need one are reported as declared.
func liveProbe(pack domain.Pack) conformance.ServerProbe {
	synthetic := "conformance-" + strings.ToLower(rand.Text())
	manifest := domain.ManifestOf(pack)
	return conformance.ServerProbe{
		Call:         domain.CallContract{TwinID: synthetic, ObjectiveID: synthetic, LoopID: synthetic, Pass: 1},
		SnapshotTool: manifest.SnapshotTool,
		Blind:        manifest.BlindContract,
	}
}
