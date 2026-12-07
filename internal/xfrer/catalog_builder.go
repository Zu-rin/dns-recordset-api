package xfrer

import (
	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

// Timers of the catalog SOA. Changes reach secondaries by NOTIFY, and refresh is the fallback.
// expire is long because a secondary stops serving an expired catalog, and every member
// zone would stop being updated while XFRer is unreachable.
const (
	catalogRefresh = 300
	catalogRetry   = 60
	catalogExpire  = 2419200
)

// catalogSOA uses "invalid." as names, since a catalog zone is not meant to be resolved (RFC 9432).
func catalogSOA(name string, serial uint32) *dns.SOA {
	return &dns.SOA{
		Hdr:     dns.RR_Header{Name: name, Rrtype: dns.TypeSOA, Class: dns.ClassINET, Ttl: 0},
		Ns:      "invalid.",
		Mbox:    "invalid.",
		Serial:  serial,
		Refresh: catalogRefresh,
		Retry:   catalogRetry,
		Expire:  catalogExpire,
		Minttl:  0,
	}
}

// buildCatalogRRs returns the AXFR answer of a version 2 catalog zone (RFC 9432):
// SOA, NS, the version TXT, one PTR per member, then SOA again.
func buildCatalogRRs(name string, serial uint32, members []domain.CatalogMember) []dns.RR {
	soa := catalogSOA(name, serial)
	rrs := []dns.RR{
		soa,
		&dns.NS{Hdr: dns.RR_Header{Name: name, Rrtype: dns.TypeNS, Class: dns.ClassINET, Ttl: 0}, Ns: "invalid."},
		&dns.TXT{Hdr: dns.RR_Header{Name: "version." + name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 0}, Txt: []string{"2"}},
	}
	for _, m := range members {
		rrs = append(rrs, &dns.PTR{
			Hdr: dns.RR_Header{Name: string(m.ID) + ".zones." + name, Rrtype: dns.TypePTR, Class: dns.ClassINET, Ttl: 0},
			Ptr: m.Name,
		})
	}
	return append(rrs, soa)
}
