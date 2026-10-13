package httpapi

import (
	"log"
	"net/http"

	"github.com/keepdevops/cofiswarm-dispatch/internal/presets"
)

// WithPresets attaches the preset store served under /api/presets.
func (s *Server) WithPresets(p *presets.Store) *Server { s.presets = p; return s }

func (s *Server) registerPresetRoutes(mux *http.ServeMux) {
	if s.presets == nil {
		log.Printf("dispatch: no preset store attached; /api/presets not served")
		return
	}
	presets.Register(mux, s.presets)
}
