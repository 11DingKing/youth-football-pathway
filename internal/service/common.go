package service

import (
	"fmt"
	"strings"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
)

func requireRole(principal domain.Principal, roles ...domain.Role) error {
	if principal.ID <= 0 || !principal.Active {
		return fmt.Errorf("principal: %w", domain.ErrUnauthorized)
	}
	if !principal.HasRole(roles...) {
		return fmt.Errorf("role %s: %w", principal.Role, domain.ErrForbidden)
	}
	return nil
}

func normalizePage(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

func required(value, name string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", fmt.Errorf("%s is required: %w", name, domain.ErrInvalid)
	}
	return trimmed, nil
}
