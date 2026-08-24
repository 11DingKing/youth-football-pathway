package service

import (
	"context"

	"github.com/11DingKing/youth-football-pathway/internal/domain"
	"github.com/11DingKing/youth-football-pathway/internal/repository"
)

type AuditService struct {
	repo repository.Repository
}

func NewAuditService(repo repository.Repository) *AuditService {
	return &AuditService{repo: repo}
}

func (s *AuditService) List(ctx context.Context, principal domain.Principal, limit, offset int) ([]domain.AuditEvent, error) {
	if err := requireRole(principal, domain.RoleDirector, domain.RoleDisciplineOfficer); err != nil {
		return nil, err
	}
	limit, offset = normalizePage(limit, offset)
	return s.repo.ListAuditEvents(ctx, principal.CenterID, limit, offset)
}
