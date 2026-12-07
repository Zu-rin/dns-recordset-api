package domain

import "time"

type RecordSetID string

type RRType string

const (
	RRTypeA     RRType = "A"
	RRTypeAAAA  RRType = "AAAA"
	RRTypeCNAME RRType = "CNAME"
	RRTypeMX    RRType = "MX"
	RRTypeTXT   RRType = "TXT"
	RRTypeNS    RRType = "NS"
	RRTypeSRV   RRType = "SRV"
	RRTypePTR   RRType = "PTR"
	RRTypeCAA   RRType = "CAA"
)

type RecordSet struct {
	ID        RecordSetID
	ZoneID    ZoneID
	Name      string // e.g., "www" or "@"
	Type      RRType
	TTL       uint32
	Records   []Record
	Version   int64 // Optimistic locking for record set updates
	CreatedAt time.Time
	UpdatedAt time.Time
}
