package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/dnsrr"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/notifier"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

type ZoneUseCase struct {
	zoneRepo repository.ZoneRepository
	notify   zoneNotifier
	now      func() time.Time
}

func NewZoneUseCase(
	zoneRepo repository.ZoneRepository,
	notifier notifier.Notifier,
	logger *slog.Logger,
) *ZoneUseCase {
	return &ZoneUseCase{
		zoneRepo: zoneRepo,
		notify:   zoneNotifier{notifier: notifier, logger: logger},
		now:      time.Now,
	}
}

func (u *ZoneUseCase) Create(ctx context.Context, tenantID domain.TenantID, zone *domain.Zone) error {
	name, err := dnsrr.NormalizeZoneName(zone.Name)
	if err != nil {
		return err
	}
	zone.Name = name
	zone.TenantID = tenantID
	return u.zoneRepo.Create(ctx, zone)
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
	serial, err := u.zoneRepo.Delete(ctx, id, u.now())
	if err != nil {
		return err
	}
	u.notify.zoneChanged(zone.Name, serial)
	return nil
}
