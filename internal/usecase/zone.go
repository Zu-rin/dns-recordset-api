package usecase

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/dnsrr"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/notifier"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

// ZoneUseCase manages zones. Creating or deleting a zone changes the members of
// the catalog zone, which is how secondaries learn which zones to serve.
type ZoneUseCase struct {
	tenantRepo  repository.TenantRepository
	zoneRepo    repository.ZoneRepository
	catalogRepo repository.CatalogRepository
	txManager   repository.TransactionManager
	catalogZone string
	notify      zoneNotifier
	now         func() time.Time
}

// catalogZone must be a lowercase FQDN.
func NewZoneUseCase(
	tenantRepo repository.TenantRepository,
	zoneRepo repository.ZoneRepository,
	catalogRepo repository.CatalogRepository,
	txManager repository.TransactionManager,
	notifier notifier.Notifier,
	catalogZone string,
	logger *slog.Logger,
) *ZoneUseCase {
	return &ZoneUseCase{
		tenantRepo:  tenantRepo,
		zoneRepo:    zoneRepo,
		catalogRepo: catalogRepo,
		txManager:   txManager,
		catalogZone: catalogZone,
		notify:      zoneNotifier{notifier: notifier, logger: logger},
		now:         time.Now,
	}
}

func (u *ZoneUseCase) Create(ctx context.Context, tenantID domain.TenantID, zone *domain.Zone) error {
	name, err := dnsrr.NormalizeZoneName(zone.Name)
	if err != nil {
		return err
	}
	if dnsrr.IsWithin(u.catalogZone, name) {
		return fmt.Errorf("%w: zone name %s is reserved for the catalog zone", domain.ErrInvalidInput, name)
	}
	zone.Name = name
	zone.TenantID = tenantID

	return u.changeCatalog(ctx, func(ctx context.Context) error {
		// Keeps the tenant from being deleted until the zone is committed
		if err := u.tenantRepo.LockForShare(ctx, tenantID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return fmt.Errorf("%w: tenant does not exist", domain.ErrForbidden)
			}
			return err
		}
		return u.zoneRepo.Create(ctx, zone)
	})
}

func (u *ZoneUseCase) GetByID(ctx context.Context, tenantID domain.TenantID, id domain.ZoneID) (*domain.Zone, error) {
	return getOwnedZone(ctx, u.zoneRepo, tenantID, id)
}

func (u *ZoneUseCase) List(ctx context.Context, tenantID domain.TenantID, offset, limit int) ([]*domain.Zone, int64, error) {
	return u.zoneRepo.ListByTenant(ctx, tenantID, offset, limit)
}

func (u *ZoneUseCase) ListAll(ctx context.Context, offset, limit int) ([]*domain.Zone, int64, error) {
	return u.zoneRepo.ListAll(ctx, offset, limit)
}

// Update saves zone.SOA if zone.Version is still the current version.
func (u *ZoneUseCase) Update(ctx context.Context, tenantID domain.TenantID, zone *domain.Zone) error {
	if _, err := getOwnedZone(ctx, u.zoneRepo, tenantID, zone.ID); err != nil {
		return err
	}
	if err := u.zoneRepo.Update(ctx, zone, u.now()); err != nil {
		return err
	}
	u.notify.zoneChanged(zone.Name, zone.SOASerial)
	return nil
}

func (u *ZoneUseCase) Delete(ctx context.Context, tenantID domain.TenantID, id domain.ZoneID) error {
	zone, err := getOwnedZone(ctx, u.zoneRepo, tenantID, id)
	if err != nil {
		return err
	}
	if zone.Status != domain.ZoneStatusActive {
		// Only active zones are catalog members
		return u.zoneRepo.Delete(ctx, id)
	}
	return u.changeCatalog(ctx, func(ctx context.Context) error {
		return u.zoneRepo.Delete(ctx, id)
	})
}

// changeCatalog runs a change of catalog members and the catalog serial bump in one
// transaction, then notifies secondaries of the new catalog.
func (u *ZoneUseCase) changeCatalog(ctx context.Context, change func(ctx context.Context) error) error {
	var serial uint32
	err := u.txManager.WithTransaction(ctx, func(ctx context.Context) error {
		if err := change(ctx); err != nil {
			return err
		}
		var err error
		serial, err = u.catalogRepo.BumpSerial(ctx, u.now())
		return err
	})
	if err != nil {
		return err
	}
	u.notify.zoneChanged(u.catalogZone, serial)
	return nil
}
