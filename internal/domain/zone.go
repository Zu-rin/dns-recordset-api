package domain

import "time"

type ZoneID string

type ZoneStatus string

const (
	ZoneStatusActive  ZoneStatus = "ACTIVE"
	ZoneStatusPending ZoneStatus = "PENDING"
	ZoneStatusError   ZoneStatus = "ERROR"
	ZoneStatusDeleted ZoneStatus = "DELETED"
)

type Zone struct {
	ID        ZoneID
	TenantID  TenantID
	Name      string // FQDN, e.g., "example.com."
	Status    ZoneStatus
	SOASerial uint32
	SOA       SOAParams
	Version   int64 // Optimistic locking
	CreatedAt time.Time
	UpdatedAt time.Time
}

type SOAParams struct {
	PrimaryNS  string // e.g., "ns1.dnsservice.example."
	AdminEmail string // e.g., "admin.dnsservice.example."
	Refresh    uint32
	Retry      uint32
	Expire     uint32
	MinimumTTL uint32
}

// IncrementSerial generates the next SOA serial using Unix epoch time.
// If the current serial is already >= the current epoch, it increments by 1.
func (z *Zone) IncrementSerial(now time.Time) uint32 {
	epoch := uint32(now.Unix())
	if z.SOASerial >= epoch {
		return z.SOASerial + 1
	}
	return epoch
}
