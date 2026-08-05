package cli

import (
	"encoding/json"
	"os"

	"numen/internal/core/persona"
)

func (a *App) StylesImport(userID, file string) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		Failure("invalid", "STYLE_READ_FAILED", err.Error())
		return
	}
	if err := persona.ValidatePayloadSize(data); err != nil {
		Failure("invalid", "STYLE_TOO_LARGE", err.Error())
		return
	}
	var style persona.StyleEntry
	if err := json.Unmarshal(data, &style); err != nil {
		Failure("invalid", "STYLE_PARSE_FAILED", err.Error())
		return
	}
	style, err = a.Personas.ImportStyleEntry(userID, style)
	if err != nil {
		Failure("denied", "STYLE_REJECTED", err.Error())
		return
	}
	Success(map[string]any{"styleEntry": style})
}

func (a *App) StylesList(userID string) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	styles, err := a.Personas.ListStyleEntries(userID)
	if err != nil {
		Failure("denied", "STYLE_LIST_FAILED", err.Error())
		return
	}
	Success(map[string]any{"styleEntries": styles})
}

func (a *App) StylesShow(userID, styleID string) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	style, err := a.Personas.GetStyleEntry(userID, styleID)
	if err != nil {
		Failure("not_found", "STYLE_NOT_FOUND", err.Error())
		return
	}
	Success(map[string]any{"styleEntry": style})
}

func (a *App) StylesSetEnabled(userID, styleID string, enabled bool) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	style, err := a.Personas.SetStyleEntryEnabled(userID, styleID, enabled)
	if err != nil {
		Failure("not_found", "STYLE_UPDATE_FAILED", err.Error())
		return
	}
	Success(map[string]any{"styleEntry": style})
}
