package service

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

// UpdateRecordSetInput replaces the records of a record set.
// TTL is kept when nil. Version must match the current version.
type UpdateRecordSetInput struct {
	ID      domain.RecordSetID
	TTL     *uint32
	Records []domain.Record
	Version int64
}

type RecordSetService interface {
	Create(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, rs *domain.RecordSet) error
	GetByID(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) (*domain.RecordSet, error)
	List(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error)
	Update(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, in UpdateRecordSetInput) (*domain.RecordSet, error)
	Delete(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) error
}
