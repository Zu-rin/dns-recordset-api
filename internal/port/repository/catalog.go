package repository

import (
	"context"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

// CatalogRepository holds the SOA serial of the catalog zone. Its members are the active zones.
type CatalogRepository interface {
	// BumpSerial applies domain.NextSerial atomically and returns the new serial.
	// Call it in the transaction that adds or removes a member.
	BumpSerial(ctx context.Context, now time.Time) (uint32, error)

	GetSerial(ctx context.Context) (uint32, error)

	// GetForTransfer returns the serial and the members, ordered by name, from one snapshot.
	GetForTransfer(ctx context.Context) (uint32, []domain.CatalogMember, error)
}
