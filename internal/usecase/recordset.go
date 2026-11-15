package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/notifier"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

type RecordSetUseCase struct {
	recordSetRepo repository.RecordSetRepository
	zoneRepo      repository.ZoneRepository
	txManager     repository.TransactionManager
	notifier      notifier.Notifier
	logger        *slog.Logger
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
		notifier:      notifier,
		logger:        logger,
	}
}

func (u *RecordSetUseCase) Create(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, rs *domain.RecordSet) error {
	zone, err := u.zoneRepo.GetByID(ctx, zoneID)
	if err != nil {
		return err
	}
	if zone.TenantID != tenantID {
		return domain.ErrForbidden
	}
	if zone.Status != domain.ZoneStatusActive {
		return domain.ErrZoneNotActive
	}

	rs.ZoneID = zoneID
	var newSerial uint32

	err = u.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := u.recordSetRepo.Create(txCtx, rs); err != nil {
			return err
		}
		newSerial = zone.IncrementSerial(time.Now())
		return u.zoneRepo.IncrementSerialAndVersion(txCtx, zoneID, newSerial)
	})
	if err != nil {
		return err
	}

	u.notifyAsync(zone.Name, newSerial)
	return nil
}

func (u *RecordSetUseCase) GetByID(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) (*domain.RecordSet, error) {
	zone, err := u.zoneRepo.GetByID(ctx, zoneID)
	if err != nil {
		return nil, err
	}
	if zone.TenantID != tenantID {
		return nil, domain.ErrForbidden
	}

	rs, err := u.recordSetRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if rs.ZoneID != zoneID {
		return nil, domain.ErrNotFound
	}
	return rs, nil
}

func (u *RecordSetUseCase) List(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error) {
	zone, err := u.zoneRepo.GetByID(ctx, zoneID)
	if err != nil {
		return nil, 0, err
	}
	if zone.TenantID != tenantID {
		return nil, 0, domain.ErrForbidden
	}
	return u.recordSetRepo.ListByZone(ctx, zoneID, offset, limit)
}

func (u *RecordSetUseCase) Update(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, rs *domain.RecordSet) error {
	zone, err := u.zoneRepo.GetByID(ctx, zoneID)
	if err != nil {
		return err
	}
	if zone.TenantID != tenantID {
		return domain.ErrForbidden
	}
	if zone.Status != domain.ZoneStatusActive {
		return domain.ErrZoneNotActive
	}

	existing, err := u.recordSetRepo.GetByID(ctx, rs.ID)
	if err != nil {
		return err
	}
	if existing.ZoneID != zoneID {
		return domain.ErrNotFound
	}

	var newSerial uint32
	err = u.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := u.recordSetRepo.Update(txCtx, rs); err != nil {
			return err
		}
		if err := u.recordSetRepo.ReplaceRecords(txCtx, rs.ID, rs.Records); err != nil {
			return err
		}
		newSerial = zone.IncrementSerial(time.Now())
		return u.zoneRepo.IncrementSerialAndVersion(txCtx, zoneID, newSerial)
	})
	if err != nil {
		return err
	}

	u.notifyAsync(zone.Name, newSerial)
	return nil
}

func (u *RecordSetUseCase) Delete(ctx context.Context, tenantID domain.TenantID, zoneID domain.ZoneID, id domain.RecordSetID) error {
	zone, err := u.zoneRepo.GetByID(ctx, zoneID)
	if err != nil {
		return err
	}
	if zone.TenantID != tenantID {
		return domain.ErrForbidden
	}

	existing, err := u.recordSetRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if existing.ZoneID != zoneID {
		return domain.ErrNotFound
	}

	var newSerial uint32
	err = u.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		if err := u.recordSetRepo.Delete(txCtx, id); err != nil {
			return err
		}
		newSerial = zone.IncrementSerial(time.Now())
		return u.zoneRepo.IncrementSerialAndVersion(txCtx, zoneID, newSerial)
	})
	if err != nil {
		return err
	}

	u.notifyAsync(zone.Name, newSerial)
	return nil
}

func (u *RecordSetUseCase) notifyAsync(zoneName string, serial uint32) {
	if u.notifier == nil {
		return
	}
	go func() {
		if err := u.notifier.NotifyZoneChanged(context.Background(), zoneName, serial); err != nil {
			u.logger.Error("failed to send DNS NOTIFY", "zone", zoneName, "error", err)
		}
	}()
}
