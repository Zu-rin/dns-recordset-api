package repository

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type RecordSetRepository interface {
	Create(ctx context.Context, rs *domain.RecordSet) error
	GetByID(ctx context.Context, id domain.RecordSetID) (*domain.RecordSet, error)
	ListByZone(ctx context.Context, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error)

	// Update saves the TTL and records if rs.Version matches, then increments
	// the version. rs receives the new version and updated_at.
	Update(ctx context.Context, rs *domain.RecordSet) error

	Delete(ctx context.Context, id domain.RecordSetID) error
}
