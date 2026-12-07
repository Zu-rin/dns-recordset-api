// Package dnsrr converts record sets to DNS resource records.
// Record values are RDATA in zone file presentation format, and relative
// names in them are resolved against the zone, as in a zone file.
package dnsrr

import (
	"fmt"
	"strings"

	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

var supportedTypes = map[domain.RRType]uint16{
	domain.RRTypeA:     dns.TypeA,
	domain.RRTypeAAAA:  dns.TypeAAAA,
	domain.RRTypeCNAME: dns.TypeCNAME,
	domain.RRTypeMX:    dns.TypeMX,
	domain.RRTypeTXT:   dns.TypeTXT,
	domain.RRTypeNS:    dns.TypeNS,
	domain.RRTypeSRV:   dns.TypeSRV,
	domain.RRTypePTR:   dns.TypePTR,
	domain.RRTypeCAA:   dns.TypeCAA,
}

// NormalizeZoneName returns the lower-case FQDN of a zone name.
func NormalizeZoneName(name string) (string, error) {
	fqdn := strings.ToLower(dns.Fqdn(name))
	if _, ok := dns.IsDomainName(fqdn); !ok || fqdn == "." {
		return "", fmt.Errorf("%w: invalid zone name %q", domain.ErrInvalidInput, name)
	}
	return fqdn, nil
}

// IsWithin reports whether name equals parent or is below it. Both must be FQDNs.
func IsWithin(parent, name string) bool {
	return dns.IsSubDomain(parent, name)
}

// OwnerName returns the FQDN of a record set name ("@" or "" means the zone apex).
func OwnerName(zoneName, name string) (string, error) {
	if name == "@" || name == "" {
		return zoneName, nil
	}
	if dns.IsFqdn(name) {
		return "", fmt.Errorf("%w: record set name must be relative to the zone: %q", domain.ErrInvalidInput, name)
	}
	owner := strings.ToLower(name) + "." + zoneName
	if _, ok := dns.IsDomainName(owner); !ok {
		return "", fmt.Errorf("%w: invalid record set name %q", domain.ErrInvalidInput, name)
	}
	return owner, nil
}

// Build returns one RR per record of rs.
func Build(zoneName string, rs *domain.RecordSet) ([]dns.RR, error) {
	rrtype, ok := supportedTypes[rs.Type]
	if !ok {
		return nil, fmt.Errorf("%w: unsupported record type %q", domain.ErrInvalidInput, rs.Type)
	}
	owner, err := OwnerName(zoneName, rs.Name)
	if err != nil {
		return nil, err
	}

	rrs := make([]dns.RR, 0, len(rs.Records))
	for _, rec := range rs.Records {
		rr, err := parseRR(zoneName, owner, rs.TTL, rs.Type, rrtype, rec.Value)
		if err != nil {
			return nil, fmt.Errorf("%w: %s record %q: %w", domain.ErrInvalidInput, rs.Type, rec.Value, err)
		}
		rrs = append(rrs, rr)
	}
	return rrs, nil
}

// Normalize validates rs, lower-cases its name ("" becomes "@") and rewrites
// its record values into canonical RDATA, with every name made absolute.
func Normalize(zoneName string, rs *domain.RecordSet) error {
	if rs.Name == "" {
		rs.Name = "@"
	}
	rs.Name = strings.ToLower(rs.Name)
	if len(rs.Records) == 0 {
		return fmt.Errorf("%w: record set needs at least one record", domain.ErrInvalidInput)
	}
	rrs, err := Build(zoneName, rs)
	if err != nil {
		return err
	}

	if rs.Type == domain.RRTypeCNAME {
		if len(rrs) > 1 {
			return fmt.Errorf("%w: CNAME record set must have exactly one record", domain.ErrInvalidInput)
		}
		if rrs[0].Header().Name == zoneName {
			return fmt.Errorf("%w: CNAME is not allowed at the zone apex", domain.ErrInvalidInput)
		}
	}

	seen := make(map[string]bool, len(rrs))
	for i, rr := range rrs {
		value := rdata(rr)
		if seen[value] {
			return fmt.Errorf("%w: duplicate record %q", domain.ErrInvalidInput, value)
		}
		seen[value] = true
		rs.Records[i].Value = value
	}
	return nil
}

func parseRR(zoneName, owner string, ttl uint32, t domain.RRType, rrtype uint16, value string) (dns.RR, error) {
	// A line break would let the value inject extra lines into the zone text.
	if strings.TrimSpace(value) == "" || strings.ContainsAny(value, "\r\n") {
		return nil, fmt.Errorf("value must be a non-empty single line")
	}

	zp := dns.NewZoneParser(strings.NewReader(fmt.Sprintf("%s %d IN %s %s", owner, ttl, t, value)), zoneName, "")
	rr, ok := zp.Next()
	if !ok {
		if err := zp.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("no record parsed")
	}
	if _, more := zp.Next(); more {
		return nil, fmt.Errorf("value must contain exactly one record")
	}
	if err := zp.Err(); err != nil {
		return nil, err
	}
	if rr.Header().Rrtype != rrtype {
		return nil, fmt.Errorf("parsed as %s", dns.TypeToString[rr.Header().Rrtype])
	}
	return rr, nil
}

func rdata(rr dns.RR) string {
	return strings.TrimPrefix(rr.String(), rr.Header().String())
}
