package cli

import (
	"encoding/json"
	"os"

	"numen/internal/core/persona"
)

func (a *App) RolesImport(userID, file string) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		Failure("invalid", "ROLE_CARD_READ_FAILED", err.Error())
		return
	}
	if err := persona.ValidatePayloadSize(data); err != nil {
		Failure("invalid", "ROLE_CARD_TOO_LARGE", err.Error())
		return
	}
	var card persona.RoleCard
	if err := json.Unmarshal(data, &card); err != nil {
		Failure("invalid", "ROLE_CARD_PARSE_FAILED", err.Error())
		return
	}
	card, err = a.Personas.ImportRoleCard(userID, card)
	if err != nil {
		Failure("denied", "ROLE_CARD_REJECTED", err.Error())
		return
	}
	Success(map[string]any{"roleCard": card})
}

func (a *App) RolesList(userID string) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	cards, err := a.Personas.ListRoleCards(userID)
	if err != nil {
		Failure("denied", "ROLE_CARD_LIST_FAILED", err.Error())
		return
	}
	Success(map[string]any{"roleCards": cards})
}

func (a *App) RolesShow(userID, roleID string) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	card, err := a.Personas.GetRoleCard(userID, roleID)
	if err != nil {
		Failure("not_found", "ROLE_CARD_NOT_FOUND", err.Error())
		return
	}
	Success(map[string]any{"roleCard": card})
}

func (a *App) RolesSetEnabled(userID, roleID string, enabled bool) {
	if a.Personas == nil {
		Failure("tool_error", "PERSONA_UNAVAILABLE", "persona service not configured")
		return
	}
	card, err := a.Personas.SetRoleCardEnabled(userID, roleID, enabled)
	if err != nil {
		Failure("not_found", "ROLE_CARD_UPDATE_FAILED", err.Error())
		return
	}
	Success(map[string]any{"roleCard": card})
}
