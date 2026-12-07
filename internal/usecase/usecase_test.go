package usecase

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/service"
)

const (
	tenantA = domain.TenantID("tenant-a")
	tenantB = domain.TenantID("tenant-b")
	zoneID  = domain.ZoneID("zone-1")
)

type fakeZoneRepo struct {
	zone      *domain.Zone
	serial    uint32
	bumps     int
	createErr error
}

func (f *fakeZoneRepo) Create(_ context.Context, zone *domain.Zone) error {
	if f.createErr != nil {
		return f.createErr
	}
	zone.ID = "zone-new"
	zone.Status = domain.ZoneStatusActive
	return nil
}
func (f *fakeZoneRepo) GetByID(_ context.Context, id domain.ZoneID) (*domain.Zone, error) {
	if f.zone == nil || f.zone.ID != id {
		return nil, domain.ErrNotFound
	}
	z := *f.zone
	return &z, nil
}
func (f *fakeZoneRepo) ListByTenant(context.Context, domain.TenantID, int, int) ([]*domain.Zone, int64, error) {
	return nil, 0, nil
}
func (f *fakeZoneRepo) ListAll(context.Context, int, int) ([]*domain.Zone, int64, error) {
	return nil, 0, nil
}
func (f *fakeZoneRepo) HasZones(_ context.Context, tenantID domain.TenantID) (bool, error) {
	return f.zone != nil && f.zone.TenantID == tenantID && f.zone.Status != domain.ZoneStatusDeleted, nil
}
func (f *fakeZoneRepo) Update(_ context.Context, zone *domain.Zone, _ time.Time) error {
	if zone.Version != f.zone.Version {
		return domain.ErrVersionConflict
	}
	f.serial++
	zone.SOASerial = f.serial
	zone.Version++
	return nil
}
func (f *fakeZoneRepo) Delete(context.Context, domain.ZoneID) error {
	f.zone.Status = domain.ZoneStatusDeleted
	return nil
}
func (f *fakeZoneRepo) BumpSerial(context.Context, domain.ZoneID, time.Time) (uint32, error) {
	f.bumps++
	f.serial++
	return f.serial, nil
}
func (f *fakeZoneRepo) GetForTransfer(context.Context, string) (*domain.Zone, []*domain.RecordSet, error) {
	return nil, nil, domain.ErrNotFound
}

// fakeTenantRepo knows tenantA and tenantB. Deleted tenants are removed from the map.
type fakeTenantRepo struct {
	live    map[domain.TenantID]bool
	deleted []domain.TenantID
}

func (f *fakeTenantRepo) Create(context.Context, *domain.Tenant) error { return nil }
func (f *fakeTenantRepo) GetByID(_ context.Context, id domain.TenantID) (*domain.Tenant, error) {
	if !f.live[id] {
		return nil, domain.ErrNotFound
	}
	return &domain.Tenant{ID: id}, nil
}
func (f *fakeTenantRepo) List(context.Context, int, int) ([]*domain.Tenant, int64, error) {
	return nil, 0, nil
}
func (f *fakeTenantRepo) Update(context.Context, *domain.Tenant) error { return nil }
func (f *fakeTenantRepo) Delete(_ context.Context, id domain.TenantID) error {
	if !f.live[id] {
		return domain.ErrNotFound
	}
	delete(f.live, id)
	f.deleted = append(f.deleted, id)
	return nil
}
func (f *fakeTenantRepo) LockForUpdate(ctx context.Context, id domain.TenantID) error {
	_, err := f.GetByID(ctx, id)
	return err
}
func (f *fakeTenantRepo) LockForShare(ctx context.Context, id domain.TenantID) error {
	_, err := f.GetByID(ctx, id)
	return err
}
func (f *fakeTenantRepo) EnsureAdmin(context.Context, *domain.Tenant) error { return nil }

type fakeCatalogRepo struct{ serial uint32 }

func (f *fakeCatalogRepo) BumpSerial(context.Context, time.Time) (uint32, error) {
	f.serial++
	return f.serial, nil
}
func (f *fakeCatalogRepo) GetSerial(context.Context) (uint32, error) { return f.serial, nil }
func (f *fakeCatalogRepo) GetForTransfer(context.Context) (uint32, []domain.CatalogMember, error) {
	return f.serial, nil, nil
}

type fakeRecordSetRepo struct {
	sets      map[domain.RecordSetID]*domain.RecordSet
	updateErr error
}

func (f *fakeRecordSetRepo) Create(_ context.Context, rs *domain.RecordSet) error {
	rs.ID = "rs-new"
	rs.Version = 1
	f.sets[rs.ID] = rs
	return nil
}
func (f *fakeRecordSetRepo) GetByID(_ context.Context, id domain.RecordSetID) (*domain.RecordSet, error) {
	rs, ok := f.sets[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	c := *rs
	return &c, nil
}
func (f *fakeRecordSetRepo) ListByZone(context.Context, domain.ZoneID, int, int) ([]*domain.RecordSet, int64, error) {
	return nil, 0, nil
}
func (f *fakeRecordSetRepo) Update(_ context.Context, rs *domain.RecordSet) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.sets[rs.ID] = rs
	return nil
}
func (f *fakeRecordSetRepo) Delete(_ context.Context, id domain.RecordSetID) error {
	delete(f.sets, id)
	return nil
}

type passthroughTx struct{}

func (passthroughTx) WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type notification struct {
	zone   string
	serial uint32
}

type fakeNotifier struct{ ch chan notification }

func (f *fakeNotifier) NotifyZoneChanged(_ context.Context, zoneName string, serial uint32) error {
	f.ch <- notification{zoneName, serial}
	return nil
}

func (f *fakeNotifier) expect(t *testing.T, want notification) {
	t.Helper()
	select {
	case got := <-f.ch:
		if got != want {
			t.Errorf("NOTIFY = %+v, want %+v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("NOTIFY was not sent")
	}
}

func (f *fakeNotifier) expectNone(t *testing.T) {
	t.Helper()
	select {
	case got := <-f.ch:
		t.Errorf("unexpected NOTIFY %+v", got)
	case <-time.After(50 * time.Millisecond):
	}
}

const catalogZone = "catalog.dnsaas.internal."

type fixture struct {
	tenants  *fakeTenantRepo
	catalog  *fakeCatalogRepo
	zones    *fakeZoneRepo
	sets     *fakeRecordSetRepo
	notifier *fakeNotifier
	tenantUC *TenantUseCase
	zoneUC   *ZoneUseCase
	rsUC     *RecordSetUseCase
}

func newFixture() *fixture {
	f := &fixture{
		tenants: &fakeTenantRepo{live: map[domain.TenantID]bool{tenantA: true, tenantB: true}},
		catalog: &fakeCatalogRepo{serial: 500},
		zones: &fakeZoneRepo{
			zone:   &domain.Zone{ID: zoneID, TenantID: tenantA, Name: "example.com.", Status: domain.ZoneStatusActive, Version: 3},
			serial: 100,
		},
		sets: &fakeRecordSetRepo{sets: map[domain.RecordSetID]*domain.RecordSet{
			"rs-1": {ID: "rs-1", ZoneID: zoneID, Name: "www", Type: domain.RRTypeA, TTL: 300, Version: 2,
				Records: []domain.Record{{Value: "192.0.2.1"}}},
		}},
		notifier: &fakeNotifier{ch: make(chan notification, 4)},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f.tenantUC = NewTenantUseCase(f.tenants, f.zones, passthroughTx{})
	f.zoneUC = NewZoneUseCase(f.tenants, f.zones, f.catalog, passthroughTx{}, f.notifier, catalogZone, logger)
	f.rsUC = NewRecordSetUseCase(f.sets, f.zones, passthroughTx{}, f.notifier, logger)
	return f
}

func TestRecordSetCreateNormalizesAndNotifies(t *testing.T) {
	f := newFixture()
	rs := &domain.RecordSet{Name: "@", Type: domain.RRTypeMX, TTL: 300, Records: []domain.Record{{Value: "10 mail"}}}

	if err := f.rsUC.Create(context.Background(), tenantA, zoneID, rs); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if got := rs.Records[0].Value; got != "10 mail.example.com." {
		t.Errorf("stored value = %q", got)
	}
	f.notifier.expect(t, notification{"example.com.", 101})
}

func TestRecordSetCreateRejectsInvalidValue(t *testing.T) {
	f := newFixture()
	rs := &domain.RecordSet{Name: "www", Type: domain.RRTypeA, TTL: 300, Records: []domain.Record{{Value: "not-an-ip"}}}

	err := f.rsUC.Create(context.Background(), tenantA, zoneID, rs)
	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("Create() error = %v, want ErrInvalidInput", err)
	}
	if f.zones.bumps != 0 {
		t.Error("serial must not change on a rejected request")
	}
	f.notifier.expectNone(t)
}

func TestRecordSetOtherTenantIsForbidden(t *testing.T) {
	f := newFixture()
	_, err := f.rsUC.GetByID(context.Background(), tenantB, zoneID, "rs-1")
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("GetByID() error = %v, want ErrForbidden", err)
	}
}

func TestRecordSetUpdateKeepsNameAndType(t *testing.T) {
	f := newFixture()
	rs, err := f.rsUC.Update(context.Background(), tenantA, zoneID, service.UpdateRecordSetInput{
		ID: "rs-1", Records: []domain.Record{{Value: "192.0.2.2"}}, Version: 2,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if rs.Name != "www" || rs.Type != domain.RRTypeA || rs.TTL != 300 {
		t.Errorf("Update() changed fields it should keep: %+v", rs)
	}
	f.notifier.expect(t, notification{"example.com.", 101})
}

func TestRecordSetUpdateConflictDoesNotNotify(t *testing.T) {
	f := newFixture()
	f.sets.updateErr = domain.ErrVersionConflict
	_, err := f.rsUC.Update(context.Background(), tenantA, zoneID, service.UpdateRecordSetInput{
		ID: "rs-1", Records: []domain.Record{{Value: "192.0.2.2"}}, Version: 1,
	})
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("Update() error = %v, want ErrVersionConflict", err)
	}
	f.notifier.expectNone(t)
}

func TestZoneUpdateUsesClientVersion(t *testing.T) {
	f := newFixture()
	zone, _ := f.zoneUC.GetByID(context.Background(), tenantA, zoneID)

	zone.Version = 2 // stale
	if err := f.zoneUC.Update(context.Background(), tenantA, zone); !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("Update() with stale version error = %v, want ErrVersionConflict", err)
	}
	f.notifier.expectNone(t)

	zone.Version = 3
	if err := f.zoneUC.Update(context.Background(), tenantA, zone); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	f.notifier.expect(t, notification{"example.com.", 101})
}

func TestZoneDeleteNotifiesCatalogAndHidesZone(t *testing.T) {
	f := newFixture()
	if err := f.zoneUC.Delete(context.Background(), tenantA, zoneID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	// Secondaries remove the zone when it leaves the catalog, so only the catalog is notified
	f.notifier.expect(t, notification{catalogZone, 501})
	f.notifier.expectNone(t)

	if _, err := f.zoneUC.GetByID(context.Background(), tenantA, zoneID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("GetByID() after delete error = %v, want ErrNotFound", err)
	}
}

func TestZoneCreateNotifiesCatalog(t *testing.T) {
	f := newFixture()
	zone := &domain.Zone{Name: "Example.ORG"}
	if err := f.zoneUC.Create(context.Background(), tenantA, zone); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if zone.Name != "example.org." || zone.TenantID != tenantA {
		t.Errorf("zone = %+v", zone)
	}
	f.notifier.expect(t, notification{catalogZone, 501})
}

func TestZoneCreateRejectsCatalogName(t *testing.T) {
	for _, name := range []string{"catalog.dnsaas.internal.", "x.zones.catalog.dnsaas.internal."} {
		f := newFixture()
		err := f.zoneUC.Create(context.Background(), tenantA, &domain.Zone{Name: name})
		if !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("Create(%s) error = %v, want ErrInvalidInput", name, err)
		}
		if f.catalog.serial != 500 {
			t.Error("catalog serial must not change on a rejected request")
		}
	}
	// A sibling of the catalog zone is a normal zone
	f := newFixture()
	if err := f.zoneUC.Create(context.Background(), tenantA, &domain.Zone{Name: "dnsaas.internal."}); err != nil {
		t.Errorf("Create(dnsaas.internal.) error = %v", err)
	}
}

func TestZoneCreateFailureDoesNotNotify(t *testing.T) {
	f := newFixture()
	f.zones.createErr = domain.ErrConflict
	err := f.zoneUC.Create(context.Background(), tenantA, &domain.Zone{Name: "example.org."})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("Create() error = %v, want ErrConflict", err)
	}
	f.notifier.expectNone(t)
}

func TestTenantDeleteRejectedWhileZonesRemain(t *testing.T) {
	f := newFixture()
	if err := f.tenantUC.Delete(context.Background(), tenantA); !errors.Is(err, domain.ErrTenantHasZones) {
		t.Fatalf("Delete() error = %v, want ErrTenantHasZones", err)
	}
	if len(f.tenants.deleted) != 0 {
		t.Error("tenant must not be deleted while it has zones")
	}

	// Deleted zones do not block the deletion
	if err := f.zoneUC.Delete(context.Background(), tenantA, zoneID); err != nil {
		t.Fatalf("zone Delete() error = %v", err)
	}
	if err := f.tenantUC.Delete(context.Background(), tenantA); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := f.tenantUC.Delete(context.Background(), tenantA); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second Delete() error = %v, want ErrNotFound", err)
	}
}

func TestZoneCreateForDeletedTenantIsForbidden(t *testing.T) {
	f := newFixture()
	if err := f.tenantUC.Delete(context.Background(), tenantB); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	err := f.zoneUC.Create(context.Background(), tenantB, &domain.Zone{Name: "example.org."})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("Create() error = %v, want ErrForbidden", err)
	}
	f.notifier.expectNone(t)
}
