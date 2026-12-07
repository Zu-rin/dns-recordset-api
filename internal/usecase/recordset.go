package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/dnsrr"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/notifier"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
	"github.com/Zu-rin/dns-recordset-api/internal/port/service"
)

type RecordSetUseCase struct {
	recordSetRepo repository.RecordSetRepository
	zoneRepo      repository.ZoneRepository
	txManager     repository.TransactionManager
	notify        zoneNotifier
	now           func() time.Time
}

func NewRecordSetUseCase(
	recordSetRepo repository.RecordSetRepository,
	zoneRepo repository.ZoneRepository,
	txManager repository.TransactionManager,
	notifier notifier.Notifier,
	logger *slog.Logger,
) *RecordSetUseCase {
	return &RecordSetUseCase{
		recordSetRepo: recordSetRepo,
		zoneRepo:      zoneRepo,
		txManager:     txManager,
		notify:        zoneNotifier{notifier: notifier, logger: logger},
		now:           time.Now,
	}
}

func (u *RecordSetUseCase) Create(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, rs *domain.RecordSet) error {
	zone, err := u.getActiveZone(ctx, tenantID, zoneID)
	if err != nil {
		return err
	}
	rs.ZoneID = zoneID
	if err := dnsrr.Normalize(zone.Name, rs); err != nil {
		return err
	}

	return u.changeZone(ctx, zone, func(txCtx context.Context) error {
		return u.recordSetRepo.Create(txCtx, rs)
	})
}

func (u *RecordSetUseCase) GetByID(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) (*domain.RecordSet, error) {
	if _, err := getOwnedZone(ctx, u.zoneRepo, tenantID, zoneID); err != nil {
		return nil, err
	}
	return u.getInZone(ctx, zoneID, id)
}

func (u *RecordSetUseCase) List(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error) {
	if _, err := getOwnedZone(ctx, u.zoneRepo, tenantID, zoneID); err != nil {
		return nil, 0, err
	}
	return u.recordSetRepo.ListByZone(ctx, zoneID, offset, limit)
}

func (u *RecordSetUseCase) Update(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, in service.UpdateRecordSetInput) (*domain.RecordSet, error) {
	zone, err := u.getActiveZone(ctx, tenantID, zoneID)
	if err != nil {
		return nil, err
	}
	rs, err := u.getInZone(ctx, zoneID, in.ID)
	if err != nil {
		return nil, err
	}

	rs.Records = in.Records
	rs.Version = in.Version
	if in.TTL != nil {
		rs.TTL = *in.TTL
	}
	if err := dnsrr.Normalize(zone.Name, rs); err != nil {
		return nil, err
	}

	err = u.changeZone(ctx, zone, func(txCtx context.Context) error {
		return u.recordSetRepo.Update(txCtx, rs)
	})
	if err != nil {
		return nil, err
	}
	return rs, nil
}

func (u *RecordSetUseCase) Delete(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) error {
	zone, err := u.getActiveZone(ctx, tenantID, zoneID)
	if err != nil {
		return err
	}
	if _, err := u.getInZone(ctx, zoneID, id); err != nil {
		return err
	}

	return u.changeZone(ctx, zone, func(txCtx context.Context) error {
		return u.recordSetRepo.Delete(txCtx, id)
	})
}

func (u *RecordSetUseCase) getActiveZone(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID) (*domain.Zone, error) {
	zone, err := getOwnedZone(ctx, u.zoneRepo, tenantID, zoneID)
	if err != nil {
		return nil, err
	}
	if zone.Status != domain.ZoneStatusActive {
		return nil, domain.ErrZoneNotActive
	}
	return zone, nil
}

func (u *RecordSetUseCase) getInZone(ctx context.Context, zoneID domain.ZoneID, id domain.RecordSetID) (*domain.RecordSet, error) {
	rs, err := u.recordSetRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if rs.ZoneID != zoneID {
		return nil, domain.ErrNotFound
	}
	return rs, nil
}

// changeZone runs change and the serial bump in one transaction, so a
// secondary never sees new data under an old serial, then sends NOTIFY.
func (u *RecordSetUseCase) changeZone(ctx context.Context, zone *domain.Zone, change func(txCtx context.Context) error) error {
	var serial uint32
	err := u.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := change(txCtx); err != nil {
			return err
		}
		var err error
		serial, err = u.zoneRepo.BumpSerial(txCtx, zone.ID, u.now())
		return err
	})
	if err != nil {
		return err
	}
	u.notify.zoneChanged(zone.Name, serial)
	return nil
}
