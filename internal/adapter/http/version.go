package httpapi

import "net/http"

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	toolCount := 0
	if s.App.Registry != nil {
		toolCount = len(s.App.Registry.ListDefinitions())
	}
	writeSuccess(w, http.StatusOK, map[string]any{
		"version":   s.App.Version,
		"model":     s.App.Model,
		"storeMode": s.App.Mode,
		"toolCount": toolCount,
	})
}
