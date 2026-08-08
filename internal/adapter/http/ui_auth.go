package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	corewebui "numen/internal/core/webui"
)

type uiIdentityKey struct{}

func uiIdentityFrom(r *http.Request) (corewebui.LocalToken, bool) {
	lt, ok := r.Context().Value(uiIdentityKey{}).(corewebui.LocalToken)
	return lt, ok
}

// requireUIBearer validates the browser access token before any /v1/ui route.
func (s *Server) requireUIBearer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.App.WebUI == nil {
			writeError(w, http.StatusServiceUnavailable, "denied", "WEBUI_UNAVAILABLE", "webui token store not configured")
			return
		}
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "bearer token required")
			return
		}
		lt, ok, err := s.App.WebUI.Lookup(token)
		if err != nil || !ok {
			writeError(w, http.StatusUnauthorized, "denied", "INVALID_TOKEN", "invalid access token")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), uiIdentityKey{}, lt)))
	}
}

// injectUIIdentity binds the authenticated user into query and JSON body so
// existing handlers can be reused without accepting a caller-chosen userId.
func (s *Server) injectUIIdentity(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		lt, ok := uiIdentityFrom(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "missing authenticated identity")
			return
		}
		q := r.URL.Query()
		q.Set("userId", lt.UserID)
		if _, hasRole := q["roleId"]; !hasRole && lt.DefaultRoleID != "" {
			q.Set("roleId", lt.DefaultRoleID)
		}
		r.URL.RawQuery = q.Encode()
		r.Header.Set("X-Numen-Entry", "browser")

		if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
			data, err := io.ReadAll(r.Body)
			if err == nil && len(data) > 0 {
				var body map[string]any
				if json.Unmarshal(data, &body) == nil {
					body["userId"] = lt.UserID
					if _, hasRole := body["roleId"]; !hasRole && lt.DefaultRoleID != "" {
						body["roleId"] = lt.DefaultRoleID
					}
					if b, merr := json.Marshal(body); merr == nil {
						r.Body = io.NopCloser(bytes.NewReader(b))
						r.ContentLength = int64(len(b))
					}
				}
			}
		}
		next(w, r)
	}
}

func bearerToken(r *http.Request) string {
	parts := strings.SplitN(r.Header.Get("Authorization"), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}

// authenticatedWebUser resolves the bearer token to a browser user, writing an
// unauthorized response when the token is missing or invalid.
func (s *Server) authenticatedWebUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.App.WebUI == nil {
		writeError(w, http.StatusServiceUnavailable, "denied", "WEBUI_UNAVAILABLE", "webui token store not configured")
		return "", false
	}
	token := bearerToken(r)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "bearer token required")
		return "", false
	}
	lt, ok, err := s.App.WebUI.Lookup(token)
	if err != nil || !ok {
		writeError(w, http.StatusUnauthorized, "denied", "INVALID_TOKEN", "invalid access token")
		return "", false
	}
	return lt.UserID, true
}

func (s *Server) handleUILogin(w http.ResponseWriter, r *http.Request) {
	if s.App.WebUI == nil {
		writeError(w, http.StatusServiceUnavailable, "denied", "WEBUI_UNAVAILABLE", "webui token store not configured")
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "BAD_BODY", err.Error())
		return
	}
	log.Printf("ui login attempt token=%q", body.Token)
	lt, ok, err := s.App.WebUI.Lookup(body.Token)
	if err != nil || !ok {
		log.Printf("ui login rejected token=%q", body.Token)
		writeError(w, http.StatusUnauthorized, "denied", "INVALID_TOKEN", "invalid access token")
		return
	}
	log.Printf("ui login success user=%q", lt.UserID)
	profile := corewebui.UserProfile{
		UserID:           lt.UserID,
		Operator:         lt.Operator,
		DefaultSessionID: lt.DefaultSessionID,
		DefaultRoleID:    lt.DefaultRoleID,
	}
	if s.App.Personas != nil {
		if cards, lerr := s.App.Personas.ListRoleCards(lt.UserID); lerr == nil {
			for _, c := range cards {
				profile.Roles = append(profile.Roles, c.RoleID)
			}
		}
	}
	if s.App.Sessions != nil {
		if sessions, lerr := s.App.Sessions.ListByUser(lt.UserID); lerr == nil {
			for _, sess := range sessions {
				profile.SessionSummaries = append(profile.SessionSummaries, corewebui.SessionSummary{
					SessionID: sess.SessionID,
					UserID:    sess.UserID,
					CreatedAt: sess.CreatedAt.String(),
					LastUsed:  sess.LastMessageAt.String(),
					Messages:  sess.MessageCount,
				})
			}
		}
	}
	writeSuccess(w, http.StatusOK, profile)
}

func (s *Server) handleUIMe(w http.ResponseWriter, r *http.Request) {
	lt, ok := uiIdentityFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "missing authenticated identity")
		return
	}
	writeSuccess(w, http.StatusOK, lt)
}

func (s *Server) ui(next http.HandlerFunc) http.HandlerFunc {
	return s.requireUIBearer(s.injectUIIdentity(next))
}

func (s *Server) handleUIRoles(w http.ResponseWriter, r *http.Request) {
	lt, ok := uiIdentityFrom(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "denied", "TOKEN_REQUIRED", "missing authenticated identity")
		return
	}
	if s.App.Personas == nil {
		writeError(w, http.StatusServiceUnavailable, "tool_error", "PERSONA_UNAVAILABLE", "persona store not configured")
		return
	}
	cards, err := s.App.Personas.ListRoleCards(lt.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "tool_error", "ROLE_CARD_LIST_FAILED", err.Error())
		return
	}
	roles := []map[string]any{
		{"roleId": "default", "name": "Numen agent", "enabled": true},
	}
	for _, c := range cards {
		if c.RoleID == "default" {
			continue
		}
		roles = append(roles, map[string]any{
			"roleId":  c.RoleID,
			"name":    c.Name,
			"enabled": c.Enabled,
		})
	}
	writeSuccess(w, http.StatusOK, map[string]any{"roles": roles})
}
