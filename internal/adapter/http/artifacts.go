package httpapi

import (
	"net/http"
	"strings"
)

func (s *Server) handleArtifact(w http.ResponseWriter, r *http.Request) {
	if s.App.Artifacts == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "ARTIFACTS_UNAVAILABLE", "artifact store not configured")
		return
	}
	id := strings.TrimPrefix(r.PathValue("artifactId"), "artifact:")
	art, err := s.App.Artifacts.Get(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "ARTIFACT_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, art)
}
