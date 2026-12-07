package xfrer

import (
	"context"

	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/dnsrr"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

func soaRR(zone *domain.Zone) *dns.SOA {
	return &dns.SOA{
		Hdr:     dns.RR_Header{Name: zone.Name, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: zone.SOA.MinimumTTL},
		Ns:      zone.SOA.PrimaryNS,
		Mbox:    zone.SOA.AdminEmail,
		Serial:  zone.SOASerial,
		Refresh: zone.SOA.Refresh,
		Retry:   zone.SOA.Retry,
		Expire:  zone.SOA.Expire,
		Minttl:  zone.SOA.MinimumTTL,
	}
}

// buildZoneRRs returns the AXFR answer: SOA, all RRs, then SOA again.
// A deleted zone has no record sets, so it is transferred as an empty zone.
func (s *XFRServer) buildZoneRRs(ctx context.Context, zone *domain.Zone, recordSets []*domain.RecordSet) []dns.RR {
	soa := soaRR(zone)
	rrs := []dns.RR{soa}

	// Secondaries reject a zone without apex NS records, so fall back to the
	// SOA primary NS until the tenant registers its own.
	if !hasApexNS(recordSets) {
		rrs = append(rrs, &dns.NS{
			Hdr: dns.RR_Header{Name: zone.Name, Rrtype: dns.TypeNS, Class: dns.ClassINET, Ttl: zone.SOA.MinimumTTL},
			Ns:  zone.SOA.PrimaryNS,
		})
	}

	for _, rs := range recordSets {
		built, err := dnsrr.Build(zone.Name, rs)
		if err != nil {
			// Values are validated on write, so this only happens with data
			// written outside the API. Serve the rest of the zone.
			s.logger.WarnContext(ctx, "skipping invalid record set", "zone", zone.Name, "name", rs.Name, "type", rs.Type, "error", err)
			continue
		}
		rrs = append(rrs, built...)
	}

	return append(rrs, soa)
}

func hasApexNS(recordSets []*domain.RecordSet) bool {
	for _, rs := range recordSets {
		if rs.Type == domain.RRTypeNS && rs.Name == "@" && len(rs.Records) > 0 {
			return true
		}
	}
	return false
}
