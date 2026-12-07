package domain

// CatalogMember is a zone listed in the catalog zone (RFC 9432).
// Secondaries add every member as a secondary zone and remove zones that leave the catalog.
type CatalogMember struct {
	// ID becomes the member label. A re-created zone gets a new ID, so secondaries
	// treat it as a new zone instead of keeping data of the deleted one.
	ID   ZoneID
	Name string
}
