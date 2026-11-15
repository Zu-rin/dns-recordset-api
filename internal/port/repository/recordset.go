package repository

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type RecordSetRepository interface {
	Create(ctx context.Context, rs *domain.RecordSet) error
	GetByID(ctx context.Context, id domain.RecordSetID) (*domain.RecordSet, error)
	ListByZone(ctx context.Context, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error)
	Update(ctx context.Context, rs *domain.RecordSet) error
	Delete(ctx context.Context, id domain.RecordSetID) error
	ReplaceRecords(ctx context.Context, recordSetID domain.RecordSetID, records []domain.Record) error
}
