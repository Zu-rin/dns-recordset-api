package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/notifier"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

type ZoneUseCase struct {
	zoneRepo  repository.ZoneRepository
	txManager repository.TransactionManager
	notifier  notifier.Notifier
	logger    *slog.Logger
}

func NewZoneUseCase(
	zoneRepo repository.ZoneRepository,
	txManager repository.TransactionManager,
	notifier notifier.Notifier,
	logger *slog.Logger,
) *ZoneUseCase {
	return &ZoneUseCase{
		zoneRepo:  zoneRepo,
		txManager: txManager,
		notifier:  notifier,
		logger:    logger,
	}
}

func (u *ZoneUseCase) Create(ctx context.Context, tenantID domain.TenantID, zone *domain.Zone) error {
	zone.TenantID = tenantID
	return u.zoneRepo.Create(ctx, zone)
}

func (u *ZoneUseCase) GetByID(ctx context.Context, tenantID domain.TenantID, id domain.ZoneID) (*domain.Zone, error) {
	zone, err := u.zoneRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if zone.TenantID != tenantID {
		return nil, domain.ErrForbidden
	}
	return zone, nil
}

func (u *ZoneUseCase) List(ctx context.Context, tenantID domain.TenantID, offset, limit int) ([]*domain.Zone, int64, error) {
	return u.zoneRepo.ListByTenant(ctx, tenantID, offset, limit)
}

func (u *ZoneUseCase) ListAll(ctx context.Context, offset, limit int) ([]*domain.Zone, int64, error) {
	return u.zoneRepo.ListAll(ctx, offset, limit)
}

func (u *ZoneUseCase) Update(ctx context.Context, tenantID domain.TenantID, zone *domain.Zone) error {
	existing, err := u.zoneRepo.GetByID(ctx, zone.ID)
	if err != nil {
		return err
	}
	if existing.TenantID != tenantID {
		return domain.ErrForbidden
	}

	zone.TenantID = tenantID
	zone.Version = existing.Version

	var newSerial uint32
	err = u.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := u.zoneRepo.Update(txCtx, zone); err != nil {
			return err
		}
		newSerial = existing.IncrementSerial(time.Now())
		return u.zoneRepo.IncrementSerialAndVersion(txCtx, zone.ID, newSerial)
	})
	if err != nil {
		return err
	}

	u.notifyAsync(zone.Name, newSerial)
	return nil
}

func (u *ZoneUseCase) Delete(ctx context.Context, tenantID domain.TenantID, id domain.ZoneID) error {
	zone, err := u.zoneRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if zone.TenantID != tenantID {
		return domain.ErrForbidden
	}
	return u.zoneRepo.Delete(ctx, id)
}

func (u *ZoneUseCase) notifyAsync(zoneName string, serial uint32) {
	if u.notifier == nil {
		return
	}
	go func() {
		if err := u.notifier.NotifyZoneChanged(context.Background(), zoneName, serial); err != nil {
			u.logger.Error("failed to send DNS NOTIFY", "zone", zoneName, "error", err)
		}
	}()
}
