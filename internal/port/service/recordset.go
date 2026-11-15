package service

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type RecordSetService interface {
	Create(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, rs *domain.RecordSet) error
	GetByID(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) (*domain.RecordSet, error)
	List(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error)
	Update(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, rs *domain.RecordSet) error
	Delete(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) error
}
