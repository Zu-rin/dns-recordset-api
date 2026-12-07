package usecase

import (
	"context"
	"log/slog"
	"time"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/notifier"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

const notifyTimeout = 5 * time.Second

// zoneNotifier sends DNS NOTIFY after a committed change. It runs in the
// background because secondaries also catch up at the next SOA refresh,
// so a failed NOTIFY must not fail the API request.
type zoneNotifier struct {
	notifier notifier.Notifier
	logger   *slog.Logger
}

func (n zoneNotifier) zoneChanged(zoneName string, serial uint32) {
	if n.notifier == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), notifyTimeout)
		defer cancel()
		if err := n.notifier.NotifyZoneChanged(ctx, zoneName, serial); err != nil {
			n.logger.Error("failed to send DNS NOTIFY", "zone", zoneName, "serial", serial, "error", err)
		}
	}()
}

// getOwnedZone returns a zone of the tenant. A deleted zone is reported as not found.
func getOwnedZone(ctx context.Context, repo repository.ZoneRepository, tenantID domain.TenantID, id domain.ZoneID) (*domain.Zone, error) {
	zone, err := repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if zone.Status == domain.ZoneStatusDeleted {
		return nil, domain.ErrNotFound
	}
	if zone.TenantID != tenantID {
		return nil, domain.ErrForbidden
	}
	return zone, nil
}
