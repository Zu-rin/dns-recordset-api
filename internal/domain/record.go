package domain

type Record struct {
	// RDATA in zone file presentation format, e.g. "10 mail.example.com." for MX.
	Value string
}
