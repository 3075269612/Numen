package persona

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/governance"
	"numen/internal/core/run"
)

// Resolution describes the result of one role lookup.
type Resolution struct {
	RoleCardID          string
	StyleIDs            []string
	UnavailableStyleIDs []string
	Fallback            bool
	Reason              string
}

// Resolver resolves stable prompt sources for a user and role.
type Resolver interface {
	Resolve(userID, roleID string) (corectx.PromptSources, Resolution, error)
}

// Service enforces validation, versioning, audit, and role resolution.
type Service struct {
	Store  PersonaStore
	Traces run.TraceStore
	Now    func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) audit(eventType run.EventType, action string, detail map[string]any) error {
	if s.Traces == nil {
		return nil
	}
	gate := governance.AuditGate{Traces: s.Traces}
	return gate.Require(run.Trace{
		EventType: eventType,
		Kind:      "persona",
		Action:    action,
		Detail:    detail,
		Timestamp: s.now(),
	})
}

// ImportRoleCard creates or updates a user-owned role card.
func (s *Service) ImportRoleCard(userID string, card RoleCard) (RoleCard, error) {
	card.UserID = userID
	card.RoleID = strings.TrimSpace(card.RoleID)
	card.Name = strings.TrimSpace(card.Name)
	card.Setting = strings.TrimSpace(card.Setting)
	card.WorldBackground = strings.TrimSpace(card.WorldBackground)
	card.ReplyStyle = strings.TrimSpace(card.ReplyStyle)
	if err := ValidateRoleCard(card); err != nil {
		_ = s.audit(run.EventPersonaDenied, "role_card_rejected", map[string]any{
			"userId": userID, "roleId": card.RoleID, "reason": err.Error(),
		})
		return RoleCard{}, err
	}
	now := s.now()
	action := "role_card_imported"
	cur, err := s.Store.GetRoleCard(userID, card.RoleID)
	switch {
	case err == nil:
		card.Version = cur.Version + 1
		card.Enabled = cur.Enabled
		card.CreatedAt = cur.CreatedAt
		action = "role_card_updated"
	case errors.Is(err, ErrNotFound):
		card.Version = 1
		card.Enabled = false
		card.CreatedAt = now
	default:
		return RoleCard{}, err
	}
	card.UpdatedAt = now
	if err := s.audit(run.EventPersonaChanged, action, map[string]any{
		"userId": userID, "roleId": card.RoleID, "version": card.Version,
	}); err != nil {
		return RoleCard{}, err
	}
	if err := s.Store.SaveRoleCard(card); err != nil {
		return RoleCard{}, err
	}
	return card, nil
}

// GetRoleCard returns one role card owned by the user.
func (s *Service) GetRoleCard(userID, roleID string) (RoleCard, error) {
	if err := ValidateUserID(userID); err != nil {
		return RoleCard{}, err
	}
	if !ValidID(roleID) {
		return RoleCard{}, fmt.Errorf("invalid roleId")
	}
	return s.Store.GetRoleCard(userID, roleID)
}

// ListRoleCards returns all role cards owned by the user, sorted by roleId.
func (s *Service) ListRoleCards(userID string) ([]RoleCard, error) {
	if err := ValidateUserID(userID); err != nil {
		return nil, err
	}
	cards, err := s.Store.ListRoleCards(userID)
	if err != nil {
		return nil, err
	}
	sort.Slice(cards, func(i, j int) bool { return cards[i].RoleID < cards[j].RoleID })
	return cards, nil
}

// SetRoleCardEnabled enables or disables one role card.
func (s *Service) SetRoleCardEnabled(userID, roleID string, enabled bool) (RoleCard, error) {
	if err := ValidateUserID(userID); err != nil {
		return RoleCard{}, err
	}
	if !ValidID(roleID) {
		return RoleCard{}, fmt.Errorf("invalid roleId")
	}
	cur, err := s.Store.GetRoleCard(userID, roleID)
	if err != nil {
		return RoleCard{}, err
	}
	cur.Enabled = enabled
	cur.UpdatedAt = s.now()
	action := "role_card_disabled"
	if enabled {
		action = "role_card_enabled"
	}
	if err := s.audit(run.EventPersonaChanged, action, map[string]any{
		"userId": userID, "roleId": roleID, "version": cur.Version, "enabled": enabled,
	}); err != nil {
		return RoleCard{}, err
	}
	if err := s.Store.SaveRoleCard(cur); err != nil {
		return RoleCard{}, err
	}
	return cur, nil
}

// ImportStyleEntry creates or updates a user-owned style entry.
func (s *Service) ImportStyleEntry(userID string, style StyleEntry) (StyleEntry, error) {
	style.UserID = userID
	style.StyleID = strings.TrimSpace(style.StyleID)
	style.Name = strings.TrimSpace(style.Name)
	style.Format = strings.TrimSpace(style.Format)
	style.Tone = strings.TrimSpace(style.Tone)
	style.Splitting = strings.TrimSpace(style.Splitting)
	if err := ValidateStyleEntry(style); err != nil {
		_ = s.audit(run.EventPersonaDenied, "style_rejected", map[string]any{
			"userId": userID, "styleId": style.StyleID, "reason": err.Error(),
		})
		return StyleEntry{}, err
	}
	now := s.now()
	action := "style_imported"
	cur, err := s.Store.GetStyleEntry(userID, style.StyleID)
	switch {
	case err == nil:
		style.Version = cur.Version + 1
		style.Enabled = cur.Enabled
		style.CreatedAt = cur.CreatedAt
		action = "style_updated"
	case errors.Is(err, ErrNotFound):
		style.Version = 1
		style.Enabled = false
		style.CreatedAt = now
	default:
		return StyleEntry{}, err
	}
	style.UpdatedAt = now
	if err := s.audit(run.EventPersonaChanged, action, map[string]any{
		"userId": userID, "styleId": style.StyleID, "version": style.Version,
	}); err != nil {
		return StyleEntry{}, err
	}
	if err := s.Store.SaveStyleEntry(style); err != nil {
		return StyleEntry{}, err
	}
	return style, nil
}

// GetStyleEntry returns one style entry owned by the user.
func (s *Service) GetStyleEntry(userID, styleID string) (StyleEntry, error) {
	if err := ValidateUserID(userID); err != nil {
		return StyleEntry{}, err
	}
	if !ValidID(styleID) {
		return StyleEntry{}, fmt.Errorf("invalid styleId")
	}
	return s.Store.GetStyleEntry(userID, styleID)
}

// ListStyleEntries returns all style entries owned by the user, sorted by styleId.
func (s *Service) ListStyleEntries(userID string) ([]StyleEntry, error) {
	if err := ValidateUserID(userID); err != nil {
		return nil, err
	}
	styles, err := s.Store.ListStyleEntries(userID)
	if err != nil {
		return nil, err
	}
	sort.Slice(styles, func(i, j int) bool { return styles[i].StyleID < styles[j].StyleID })
	return styles, nil
}

// SetStyleEntryEnabled enables or disables one style entry.
func (s *Service) SetStyleEntryEnabled(userID, styleID string, enabled bool) (StyleEntry, error) {
	if err := ValidateUserID(userID); err != nil {
		return StyleEntry{}, err
	}
	if !ValidID(styleID) {
		return StyleEntry{}, fmt.Errorf("invalid styleId")
	}
	cur, err := s.Store.GetStyleEntry(userID, styleID)
	if err != nil {
		return StyleEntry{}, err
	}
	cur.Enabled = enabled
	cur.UpdatedAt = s.now()
	action := "style_disabled"
	if enabled {
		action = "style_enabled"
	}
	if err := s.audit(run.EventPersonaChanged, action, map[string]any{
		"userId": userID, "styleId": styleID, "version": cur.Version, "enabled": enabled,
	}); err != nil {
		return StyleEntry{}, err
	}
	if err := s.Store.SaveStyleEntry(cur); err != nil {
		return StyleEntry{}, err
	}
	return cur, nil
}

// Resolve returns stable prompt sources for a role, falling back on missing/disabled cards.
func (s *Service) Resolve(userID, roleID string) (corectx.PromptSources, Resolution, error) {
	if err := ValidateUserID(userID); err != nil {
		return corectx.PromptSources{}, Resolution{}, err
	}
	if roleID == "" {
		roleID = "default"
	}
	card, err := s.Store.GetRoleCard(userID, roleID)
	if errors.Is(err, ErrNotFound) {
		return DefaultSources(), Resolution{RoleCardID: roleID, Fallback: true, Reason: "role_card_missing"}, nil
	}
	if err != nil {
		return corectx.PromptSources{}, Resolution{}, err
	}
	if !card.Enabled {
		return DefaultSources(), Resolution{RoleCardID: roleID, Fallback: true, Reason: "role_card_disabled"}, nil
	}
	var styles []StyleEntry
	var unavailable []string
	for _, id := range card.StyleIDs {
		style, err := s.Store.GetStyleEntry(userID, id)
		if errors.Is(err, ErrNotFound) {
			unavailable = append(unavailable, id)
			continue
		}
		if err != nil {
			return corectx.PromptSources{}, Resolution{}, err
		}
		if !style.Enabled {
			unavailable = append(unavailable, id)
			continue
		}
		styles = append(styles, style)
	}
	sources := RenderSources(card, styles)
	return sources, Resolution{
		RoleCardID:          card.RoleID,
		StyleIDs:            append([]string(nil), card.StyleIDs...),
		UnavailableStyleIDs: unavailable,
	}, nil
}
