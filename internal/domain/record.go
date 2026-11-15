package domain

type Record struct {
	Value    string
	Priority *uint16 // MX, SRV only
}
