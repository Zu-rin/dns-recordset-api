package repository

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type ZoneRepository interface {
	Create(ctx context.Context, zone *domain.Zone) error
	GetByID(ctx context.Context, id domain.ZoneID) (*domain.Zone, error)
	GetByName(ctx context.Context, name string) (*domain.Zone, error)
	ListByTenant(ctx context.Context, tenantID domain.TenantID, offset, limit int) ([]*domain.Zone, int64, error)
	ListAll(ctx context.Context, offset, limit int) ([]*domain.Zone, int64, error)
	Update(ctx context.Context, zone *domain.Zone) error
	Delete(ctx context.Context, id domain.ZoneID) error

	// GetZoneWithRecords retrieves complete zone data for AXFR.
	GetZoneWithRecords(ctx context.Context, zoneName string) (*domain.Zone, []*domain.RecordSet, error)

	// IncrementSerialAndVersion atomically increments the SOA serial and version.
	IncrementSerialAndVersion(ctx context.Context, id domain.ZoneID, newSerial uint32) error
}
