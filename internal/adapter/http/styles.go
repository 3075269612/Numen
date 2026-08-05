package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"numen/internal/core/persona"
)

func (s *Server) handleStyleList(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("userId")
	if err := persona.ValidateUserID(userID); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error())
		return
	}
	styles, err := s.App.Personas.ListStyleEntries(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "STYLE_LIST_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"styleEntries": styles})
}

func (s *Server) handleStyleImport(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BODY_READ_FAILED", err.Error())
		return
	}
	if err := persona.ValidatePayloadSize(data); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "STYLE_TOO_LARGE", err.Error())
		return
	}
	var style persona.StyleEntry
	if err := json.Unmarshal(data, &style); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "STYLE_PARSE_FAILED", err.Error())
		return
	}
	style, err = s.App.Personas.ImportStyleEntry(style.UserID, style)
	if err != nil {
		writeError(w, http.StatusBadRequest, "denied", "STYLE_REJECTED", err.Error())
		return
	}
	writeSuccess(w, http.StatusCreated, map[string]any{"styleEntry": style})
}

func (s *Server) handleStyleGet(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("userId")
	style, err := s.App.Personas.GetStyleEntry(userID, r.PathValue("styleId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "STYLE_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"styleEntry": style})
}

func (s *Server) handleStyleEnable(w http.ResponseWriter, r *http.Request) {
	s.handleStyleSetEnabled(w, r, true)
}

func (s *Server) handleStyleDisable(w http.ResponseWriter, r *http.Request) {
	s.handleStyleSetEnabled(w, r, false)
}

func (s *Server) handleStyleSetEnabled(w http.ResponseWriter, r *http.Request, enabled bool) {
	userID := r.URL.Query().Get("userId")
	style, err := s.App.Personas.SetStyleEntryEnabled(userID, r.PathValue("styleId"), enabled)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "STYLE_UPDATE_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"styleEntry": style})
}
