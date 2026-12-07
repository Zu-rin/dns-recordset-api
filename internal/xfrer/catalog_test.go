package xfrer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

const testCatalog = "catalog.dnsaas.internal."

func TestBuildCatalogRRs(t *testing.T) {
	members := []domain.CatalogMember{
		{ID: "0190f5c2-0000-7000-8000-000000000001", Name: "example.com."},
		{ID: "0190f5c2-0000-7000-8000-000000000002", Name: "example.org."},
	}
	rrs := buildCatalogRRs(testCatalog, 42, members)

	want := []string{
		"catalog.dnsaas.internal.\t0\tIN\tSOA\tinvalid. invalid. 42 300 60 2419200 0",
		"catalog.dnsaas.internal.\t0\tIN\tNS\tinvalid.",
		"version.catalog.dnsaas.internal.\t0\tIN\tTXT\t\"2\"",
		"0190f5c2-0000-7000-8000-000000000001.zones.catalog.dnsaas.internal.\t0\tIN\tPTR\texample.com.",
		"0190f5c2-0000-7000-8000-000000000002.zones.catalog.dnsaas.internal.\t0\tIN\tPTR\texample.org.",
		"catalog.dnsaas.internal.\t0\tIN\tSOA\tinvalid. invalid. 42 300 60 2419200 0",
	}
	if len(rrs) != len(want) {
		t.Fatalf("got %d RRs, want %d: %v", len(rrs), len(want), rrs)
	}
	for i, rr := range rrs {
		if rr.String() != want[i] {
			t.Errorf("rr[%d] = %q, want %q", i, rr.String(), want[i])
		}
		// Every RR must survive the wire format, which also checks the member labels
		if _, err := dns.NewRR(rr.String()); err != nil {
			t.Errorf("rr[%d] does not parse: %v", i, err)
		}
	}
}

type stubZoneRepo struct{ zone *domain.Zone }

func (s stubZoneRepo) Create(context.Context, *domain.Zone) error { return nil }
func (s stubZoneRepo) GetByID(context.Context, domain.ZoneID) (*domain.Zone, error) {
	return nil, domain.ErrNotFound
}
func (s stubZoneRepo) ListByTenant(context.Context, domain.TenantID, int, int) ([]*domain.Zone, int64, error) {
	return nil, 0, nil
}
func (s stubZoneRepo) ListAll(context.Context, int, int) ([]*domain.Zone, int64, error) {
	return nil, 0, nil
}
func (s stubZoneRepo) HasZones(context.Context, domain.TenantID) (bool, error) { return false, nil }
func (s stubZoneRepo) Update(context.Context, *domain.Zone, time.Time) error   { return nil }
func (s stubZoneRepo) Delete(context.Context, domain.ZoneID) error             { return nil }
func (s stubZoneRepo) BumpSerial(context.Context, domain.ZoneID, time.Time) (uint32, error) {
	return 0, nil
}
func (s stubZoneRepo) GetForTransfer(_ context.Context, name string) (*domain.Zone, []*domain.RecordSet, error) {
	if s.zone == nil || s.zone.Name != name {
		return nil, nil, domain.ErrNotFound
	}
	return s.zone, nil, nil
}

type stubCatalogRepo struct {
	serial  uint32
	members []domain.CatalogMember
}

func (s stubCatalogRepo) BumpSerial(context.Context, time.Time) (uint32, error) { return 0, nil }
func (s stubCatalogRepo) GetSerial(context.Context) (uint32, error)             { return s.serial, nil }
func (s stubCatalogRepo) GetForTransfer(context.Context) (uint32, []domain.CatalogMember, error) {
	return s.serial, s.members, nil
}

func TestLoadRoutesCatalogAndZones(t *testing.T) {
	zone := &domain.Zone{Name: "example.com.", SOASerial: 7, SOA: domain.SOAParams{PrimaryNS: "ns1.example.", AdminEmail: "admin.example."}}
	s := NewXFRServer(stubZoneRepo{zone: zone},
		stubCatalogRepo{serial: 42, members: []domain.CatalogMember{{ID: "z1", Name: "example.com."}}},
		&Config{ListenAddr: ":0", CatalogZone: testCatalog},
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	if soa, err := s.loadSOA(ctx, testCatalog); err != nil || soa.Serial != 42 {
		t.Errorf("catalog SOA = %v, %v", soa, err)
	}
	if rrs, err := s.loadZoneRRs(ctx, testCatalog); err != nil || len(rrs) != 5 {
		t.Errorf("catalog AXFR = %v, %v", rrs, err)
	}
	if soa, err := s.loadSOA(ctx, "example.com."); err != nil || soa.Serial != 7 {
		t.Errorf("zone SOA = %v, %v", soa, err)
	}
	// A zone that is not active (e.g. deleted) is not served
	if _, err := s.loadSOA(ctx, "deleted.example."); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown zone error = %v, want ErrNotFound", err)
	}
}
