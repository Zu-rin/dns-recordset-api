package xfrer

import (
	"context"
	"fmt"
	"net"

	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

// buildZoneRRs reads zone data from DB and constructs AXFR response.
// AXFR format: SOA, all RRs, SOA (trailing).
func (s *XFRServer) buildZoneRRs(zoneName string) ([]dns.RR, error) {
	ctx := context.Background()

	zone, recordSets, err := s.zoneRepo.GetZoneWithRecords(ctx, zoneName)
	if err != nil {
		return nil, fmt.Errorf("failed to get zone data: %w", err)
	}

	var rrs []dns.RR

	soa := &dns.SOA{
		Hdr:     dns.RR_Header{Name: zoneName, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: zone.SOA.MinimumTTL},
		Ns:      zone.SOA.PrimaryNS,
		Mbox:    zone.SOA.AdminEmail,
		Serial:  zone.SOASerial,
		Refresh: zone.SOA.Refresh,
		Retry:   zone.SOA.Retry,
		Expire:  zone.SOA.Expire,
		Minttl:  zone.SOA.MinimumTTL,
	}

	// AXFR starts with SOA
	rrs = append(rrs, soa)

	// Add all record sets
	for _, rs := range recordSets {
		fqdn := rs.Name + "." + zoneName
		if rs.Name == "@" || rs.Name == "" {
			fqdn = zoneName
		}
		for _, rec := range rs.Records {
			rr, err := buildRR(fqdn, rs.Type, rs.TTL, rec)
			if err != nil {
				s.logger.Warn("skipping malformed record", "name", fqdn, "type", rs.Type, "error", err)
				continue
			}
			rrs = append(rrs, rr)
		}
	}

	// AXFR ends with SOA
	rrs = append(rrs, soa)

	return rrs, nil
}

func buildRR(fqdn string, rrType domain.RRType, ttl uint32, rec domain.Record) (dns.RR, error) {
	hdr := dns.RR_Header{Name: fqdn, Class: dns.ClassINET, Ttl: ttl}

	switch rrType {
	case domain.RRTypeA:
		ip := net.ParseIP(rec.Value)
		if ip == nil {
			return nil, fmt.Errorf("invalid A record value: %s", rec.Value)
		}
		hdr.Rrtype = dns.TypeA
		return &dns.A{Hdr: hdr, A: ip.To4()}, nil

	case domain.RRTypeAAAA:
		ip := net.ParseIP(rec.Value)
		if ip == nil {
			return nil, fmt.Errorf("invalid AAAA record value: %s", rec.Value)
		}
		hdr.Rrtype = dns.TypeAAAA
		return &dns.AAAA{Hdr: hdr, AAAA: ip.To16()}, nil

	case domain.RRTypeCNAME:
		hdr.Rrtype = dns.TypeCNAME
		return &dns.CNAME{Hdr: hdr, Target: dns.Fqdn(rec.Value)}, nil

	case domain.RRTypeMX:
		hdr.Rrtype = dns.TypeMX
		priority := uint16(10)
		if rec.Priority != nil {
			priority = *rec.Priority
		}
		return &dns.MX{Hdr: hdr, Preference: priority, Mx: dns.Fqdn(rec.Value)}, nil

	case domain.RRTypeTXT:
		hdr.Rrtype = dns.TypeTXT
		return &dns.TXT{Hdr: hdr, Txt: []string{rec.Value}}, nil

	case domain.RRTypeNS:
		hdr.Rrtype = dns.TypeNS
		return &dns.NS{Hdr: hdr, Ns: dns.Fqdn(rec.Value)}, nil

	case domain.RRTypeSRV:
		hdr.Rrtype = dns.TypeSRV
		priority := uint16(0)
		if rec.Priority != nil {
			priority = *rec.Priority
		}
		return &dns.SRV{Hdr: hdr, Priority: priority, Target: dns.Fqdn(rec.Value)}, nil

	case domain.RRTypePTR:
		hdr.Rrtype = dns.TypePTR
		return &dns.PTR{Hdr: hdr, Ptr: dns.Fqdn(rec.Value)}, nil

	case domain.RRTypeCAA:
		hdr.Rrtype = dns.TypeCAA
		return &dns.CAA{Hdr: hdr, Value: rec.Value, Tag: "issue"}, nil

	default:
		return nil, fmt.Errorf("unsupported record type: %s", rrType)
	}
}
