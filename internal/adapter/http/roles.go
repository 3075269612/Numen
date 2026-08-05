package httpapi

import (
	"encoding/json"
	"io"
	"net/http"

	"numen/internal/core/persona"
)

func (s *Server) handleRoleList(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("userId")
	if err := persona.ValidateUserID(userID); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "IDENTITY_BOUNDARY", err.Error())
		return
	}
	cards, err := s.App.Personas.ListRoleCards(userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "ROLE_CARD_LIST_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"roleCards": cards})
}

func (s *Server) handleRoleImport(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BODY_READ_FAILED", err.Error())
		return
	}
	if err := persona.ValidatePayloadSize(data); err != nil {
		writeError(w, http.StatusBadRequest, "denied", "ROLE_CARD_TOO_LARGE", err.Error())
		return
	}
	var card persona.RoleCard
	if err := json.Unmarshal(data, &card); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "ROLE_CARD_PARSE_FAILED", err.Error())
		return
	}
	card, err = s.App.Personas.ImportRoleCard(card.UserID, card)
	if err != nil {
		writeError(w, http.StatusBadRequest, "denied", "ROLE_CARD_REJECTED", err.Error())
		return
	}
	writeSuccess(w, http.StatusCreated, map[string]any{"roleCard": card})
}

func (s *Server) handleRoleGet(w http.ResponseWriter, r *http.Request) {
	userID := r.URL.Query().Get("userId")
	card, err := s.App.Personas.GetRoleCard(userID, r.PathValue("roleId"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "ROLE_CARD_NOT_FOUND", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"roleCard": card})
}

func (s *Server) handleRoleEnable(w http.ResponseWriter, r *http.Request) {
	s.handleRoleSetEnabled(w, r, true)
}

func (s *Server) handleRoleDisable(w http.ResponseWriter, r *http.Request) {
	s.handleRoleSetEnabled(w, r, false)
}

func (s *Server) handleRoleSetEnabled(w http.ResponseWriter, r *http.Request, enabled bool) {
	userID := r.URL.Query().Get("userId")
	card, err := s.App.Personas.SetRoleCardEnabled(userID, r.PathValue("roleId"), enabled)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "ROLE_CARD_UPDATE_FAILED", err.Error())
		return
	}
	writeSuccess(w, http.StatusOK, map[string]any{"roleCard": card})
}
