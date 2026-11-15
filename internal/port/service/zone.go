package service

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type ZoneService interface {
	Create(ctx context.Context, tenantID domain.TenantID, zone *domain.Zone) error
	GetByID(ctx context.Context, tenantID domain.TenantID, id domain.ZoneID) (*domain.Zone, error)
	List(ctx context.Context, tenantID domain.TenantID, offset, limit int) ([]*domain.Zone, int64, error)
	ListAll(ctx context.Context, offset, limit int) ([]*domain.Zone, int64, error)
	Update(ctx context.Context, tenantID domain.TenantID, zone *domain.Zone) error
	Delete(ctx context.Context, tenantID domain.TenantID, id domain.ZoneID) error
}
