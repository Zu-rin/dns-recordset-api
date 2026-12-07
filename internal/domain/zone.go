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
	Version   int64 // Optimistic locking for zone updates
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

// NextSerial returns the SOA serial that follows current: the Unix epoch of now,
// or current+1 when current has already reached it, so the serial always increases.
func NextSerial(current uint32, now time.Time) uint32 {
	epoch := uint32(now.Unix())
	if current >= epoch {
		return current + 1
	}
	return epoch
}
