package repository

import (
	"context"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

// Methods that bump the SOA serial take now and apply domain.NextSerial
// atomically in the DB, so concurrent changes never get the same serial.
type ZoneRepository interface {
	Create(ctx context.Context, zone *domain.Zone) error
	GetByID(ctx context.Context, id domain.ZoneID) (*domain.Zone, error)
	ListByTenant(ctx context.Context, tenantID domain.TenantID, offset, limit int) ([]*domain.Zone, int64, error)
	ListAll(ctx context.Context, offset, limit int) ([]*domain.Zone, int64, error)
	// HasZones reports whether the tenant has zones that are not deleted.
	HasZones(ctx context.Context, tenantID domain.TenantID) (bool, error)

	// Update saves the SOA params if zone.Version matches, then bumps the serial
	// and version. zone receives the new serial, version and updated_at.
	Update(ctx context.Context, zone *domain.Zone, now time.Time) error

	// Delete marks the zone DELETED. Secondaries remove it when it leaves the catalog zone.
	Delete(ctx context.Context, id domain.ZoneID) error

	// BumpSerial increments the serial of an active zone and returns it.
	BumpSerial(ctx context.Context, id domain.ZoneID, now time.Time) (uint32, error)

	// GetForTransfer returns the active zone of name and its record sets.
	GetForTransfer(ctx context.Context, name string) (*domain.Zone, []*domain.RecordSet, error)
}
