package xfrer

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

func TestChunkRRs(t *testing.T) {
	var rrs []dns.RR
	for i := 0; i < 1000; i++ {
		rr, err := dns.NewRR(fmt.Sprintf("host%d.example.com. 300 IN A 192.0.2.1", i))
		if err != nil {
			t.Fatal(err)
		}
		rrs = append(rrs, rr)
	}

	chunks := chunkRRs(rrs, 4096)
	if len(chunks) < 2 {
		t.Fatalf("expected several chunks, got %d", len(chunks))
	}
	total := 0
	for _, c := range chunks {
		size := 0
		for _, rr := range c {
			size += dns.Len(rr)
		}
		if size > 4096 {
			t.Errorf("chunk of %d bytes exceeds the limit", size)
		}
		total += len(c)
	}
	if total != len(rrs) {
		t.Errorf("chunks hold %d RRs, want %d", total, len(rrs))
	}
}

func TestBuildZoneRRsAddsApexNS(t *testing.T) {
	s := &XFRServer{logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	zone := &domain.Zone{Name: "example.com.", SOASerial: 1, SOA: domain.SOAParams{PrimaryNS: "ns1.dnsservice.example.", AdminEmail: "admin.dnsservice.example."}}

	rrs := s.buildZoneRRs(context.Background(), zone, nil)
	if len(rrs) != 3 || rrs[1].Header().Rrtype != dns.TypeNS {
		t.Fatalf("empty zone should be SOA, NS, SOA; got %v", rrs)
	}

	withNS := []*domain.RecordSet{{Name: "@", Type: domain.RRTypeNS, TTL: 300, Records: []domain.Record{{Value: "ns.example.net."}}}}
	rrs = s.buildZoneRRs(context.Background(), zone, withNS)
	if len(rrs) != 3 || rrs[1].(*dns.NS).Ns != "ns.example.net." {
		t.Fatalf("tenant NS should replace the fallback; got %v", rrs)
	}
}
