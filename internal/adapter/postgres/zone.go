package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type zoneRow struct {
	ID            string    `db:"id"`
	TenantID      string    `db:"tenant_id"`
	Name          string    `db:"name"`
	Status        string    `db:"status"`
	SOASerial     int64     `db:"soa_serial"`
	SOAPrimaryNS  string    `db:"soa_primary_ns"`
	SOAAdminEmail string    `db:"soa_admin_email"`
	SOARefresh    int       `db:"soa_refresh"`
	SOARetry      int       `db:"soa_retry"`
	SOAExpire     int       `db:"soa_expire"`
	SOAMinimumTTL int       `db:"soa_minimum_ttl"`
	Version       int64     `db:"version"`
	CreatedAt     time.Time `db:"created_at"`
	UpdatedAt     time.Time `db:"updated_at"`
}

func (r *zoneRow) toDomain() *domain.Zone {
	return &domain.Zone{
		ID:        domain.ZoneID(r.ID),
		TenantID:  domain.TenantID(r.TenantID),
		Name:      r.Name,
		Status:    domain.ZoneStatus(r.Status),
		SOASerial: uint32(r.SOASerial),
		SOA: domain.SOAParams{
			PrimaryNS:  r.SOAPrimaryNS,
			AdminEmail: r.SOAAdminEmail,
			Refresh:    uint32(r.SOARefresh),
			Retry:      uint32(r.SOARetry),
			Expire:     uint32(r.SOAExpire),
			MinimumTTL: uint32(r.SOAMinimumTTL),
		},
		Version:   r.Version,
		CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt,
	}
}

const zoneColumns = `id, tenant_id, name, status, soa_serial, soa_primary_ns, soa_admin_email, soa_refresh, soa_retry, soa_expire, soa_minimum_ttl, version, created_at, updated_at`

type ZoneRepository struct {
	db *sqlx.DB
}

func NewZoneRepository(db *sqlx.DB) *ZoneRepository {
	return &ZoneRepository{db: db}
}

func (r *ZoneRepository) Create(ctx context.Context, zone *domain.Zone) error {
	if zone.ID == "" {
		zone.ID = domain.ZoneID(uuid.Must(uuid.NewV7()).String())
	}
	now := time.Now()
	zone.CreatedAt = now
	zone.UpdatedAt = now
	zone.Version = 1
	if zone.Status == "" {
		zone.Status = domain.ZoneStatusActive
	}
	// A secondary may not have removed a deleted zone of the same name yet, so the
	// serial continues from it; a lower serial would never be transferred.
	exec := getExecutor(ctx, r.db)
	var serial int64
	err := exec.QueryRowxContext(ctx,
		`INSERT INTO zones (id, tenant_id, name, status, soa_serial, soa_primary_ns, soa_admin_email, soa_refresh, soa_retry, soa_expire, soa_minimum_ttl, version, created_at, updated_at)
		 SELECT $1, $2, $3::varchar, $4,
		        GREATEST($5::bigint, COALESCE((SELECT MAX(soa_serial) FROM zones WHERE name = $3::varchar), 0) + 1),
		        $6, $7, $8, $9, $10, $11, $12, $13, $13
		 RETURNING soa_serial`,
		string(zone.ID), string(zone.TenantID), zone.Name, string(zone.Status),
		int64(domain.NextSerial(0, now)),
		zone.SOA.PrimaryNS, zone.SOA.AdminEmail,
		int(zone.SOA.Refresh), int(zone.SOA.Retry), int(zone.SOA.Expire), int(zone.SOA.MinimumTTL),
		zone.Version, now,
	).Scan(&serial)
	if err != nil {
		return wrapWriteErr("failed to create zone", err)
	}
	zone.SOASerial = uint32(serial)
	return nil
}

func (r *ZoneRepository) GetByID(ctx context.Context, id domain.ZoneID) (*domain.Zone, error) {
	exec := getExecutor(ctx, r.db)
	var row zoneRow
	err := sqlx.GetContext(ctx, exec, &row,
		`SELECT `+zoneColumns+` FROM zones WHERE id = $1`, string(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get zone: %w", err)
	}
	return row.toDomain(), nil
}

func (r *ZoneRepository) ListByTenant(ctx context.Context, tenantID domain.TenantID, offset, limit int) ([]*domain.Zone, int64, error) {
	exec := getExecutor(ctx, r.db)

	var total int64
	if err := sqlx.GetContext(ctx, exec, &total,
		`SELECT COUNT(*) FROM zones WHERE tenant_id = $1 AND status != 'DELETED'`, string(tenantID)); err != nil {
		return nil, 0, fmt.Errorf("failed to count zones: %w", err)
	}

	var rows []zoneRow
	if err := sqlx.SelectContext(ctx, exec, &rows,
		`SELECT `+zoneColumns+` FROM zones WHERE tenant_id = $1 AND status != 'DELETED' ORDER BY created_at LIMIT $2 OFFSET $3`,
		string(tenantID), limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list zones: %w", err)
	}

	zones := make([]*domain.Zone, len(rows))
	for i, row := range rows {
		zones[i] = row.toDomain()
	}
	return zones, total, nil
}

func (r *ZoneRepository) ListAll(ctx context.Context, offset, limit int) ([]*domain.Zone, int64, error) {
	exec := getExecutor(ctx, r.db)

	var total int64
	if err := sqlx.GetContext(ctx, exec, &total,
		`SELECT COUNT(*) FROM zones WHERE status != 'DELETED'`); err != nil {
		return nil, 0, fmt.Errorf("failed to count zones: %w", err)
	}

	var rows []zoneRow
	if err := sqlx.SelectContext(ctx, exec, &rows,
		`SELECT `+zoneColumns+` FROM zones WHERE status != 'DELETED' ORDER BY created_at LIMIT $1 OFFSET $2`,
		limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list all zones: %w", err)
	}

	zones := make([]*domain.Zone, len(rows))
	for i, row := range rows {
		zones[i] = row.toDomain()
	}
	return zones, total, nil
}

func (r *ZoneRepository) HasZones(ctx context.Context, tenantID domain.TenantID) (bool, error) {
	var exists bool
	if err := sqlx.GetContext(ctx, getExecutor(ctx, r.db), &exists,
		`SELECT EXISTS (SELECT 1 FROM zones WHERE tenant_id = $1 AND status != 'DELETED')`,
		string(tenantID)); err != nil {
		return false, fmt.Errorf("failed to check zones of tenant: %w", err)
	}
	return exists, nil
}

// nextSerialSQL is domain.NextSerial evaluated on the locked row.
// epochParam is the placeholder holding the Unix time of now.
func nextSerialSQL(epochParam string) string {
	return `GREATEST(soa_serial + 1, ` + epochParam + `)`
}

func (r *ZoneRepository) Update(ctx context.Context, zone *domain.Zone, now time.Time) error {
	exec := getExecutor(ctx, r.db)
	var serial int64
	err := exec.QueryRowxContext(ctx,
		`UPDATE zones SET
			soa_primary_ns = $1, soa_admin_email = $2,
			soa_refresh = $3, soa_retry = $4, soa_expire = $5, soa_minimum_ttl = $6,
			soa_serial = `+nextSerialSQL("$7")+`,
			version = version + 1, updated_at = NOW()
		 WHERE id = $8 AND version = $9 AND status != 'DELETED'
		 RETURNING soa_serial, version, updated_at`,
		zone.SOA.PrimaryNS, zone.SOA.AdminEmail,
		int(zone.SOA.Refresh), int(zone.SOA.Retry), int(zone.SOA.Expire), int(zone.SOA.MinimumTTL),
		now.Unix(), string(zone.ID), zone.Version,
	).Scan(&serial, &zone.Version, &zone.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrVersionConflict
		}
		return fmt.Errorf("failed to update zone: %w", err)
	}
	zone.SOASerial = uint32(serial)
	return nil
}

func (r *ZoneRepository) Delete(ctx context.Context, id domain.ZoneID) error {
	exec := getExecutor(ctx, r.db)
	result, err := exec.ExecContext(ctx,
		`UPDATE zones SET status = 'DELETED', updated_at = NOW() WHERE id = $1 AND status != 'DELETED'`,
		string(id))
	if err != nil {
		return fmt.Errorf("failed to delete zone: %w", err)
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ZoneRepository) BumpSerial(ctx context.Context, id domain.ZoneID, now time.Time) (uint32, error) {
	exec := getExecutor(ctx, r.db)
	var serial int64
	err := exec.QueryRowxContext(ctx,
		`UPDATE zones SET soa_serial = `+nextSerialSQL("$2")+`, updated_at = NOW()
		 WHERE id = $1 AND status = 'ACTIVE'
		 RETURNING soa_serial`,
		string(id), now.Unix(),
	).Scan(&serial)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrZoneNotActive
		}
		return 0, fmt.Errorf("failed to bump serial: %w", err)
	}
	return uint32(serial), nil
}

func (r *ZoneRepository) GetForTransfer(ctx context.Context, name string) (*domain.Zone, []*domain.RecordSet, error) {
	// One snapshot, so the serial and the records always belong together.
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var zRow zoneRow
	err = sqlx.GetContext(ctx, tx, &zRow,
		`SELECT `+zoneColumns+` FROM zones WHERE name = $1 AND status = 'ACTIVE'`, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, fmt.Errorf("failed to get zone: %w", err)
	}
	zone := zRow.toDomain()

	type rsWithRecord struct {
		RSID     string         `db:"rs_id"`
		RSName   string         `db:"rs_name"`
		RSType   string         `db:"rs_type"`
		RSTTL    int            `db:"rs_ttl"`
		RecValue sql.NullString `db:"rec_value"`
	}

	var joined []rsWithRecord
	err = sqlx.SelectContext(ctx, tx, &joined,
		`SELECT rs.id AS rs_id, rs.name AS rs_name, rs.type AS rs_type, rs.ttl AS rs_ttl,
		        rec.value AS rec_value
		 FROM record_sets rs
		 LEFT JOIN records rec ON rec.record_set_id = rs.id
		 WHERE rs.zone_id = $1
		 ORDER BY rs.name, rs.type, rec.value`, zRow.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get zone records: %w", err)
	}

	rsMap := make(map[string]*domain.RecordSet)
	var recordSets []*domain.RecordSet
	for _, j := range joined {
		rs, exists := rsMap[j.RSID]
		if !exists {
			rs = &domain.RecordSet{
				ID:     domain.RecordSetID(j.RSID),
				ZoneID: zone.ID,
				Name:   j.RSName,
				Type:   domain.RRType(j.RSType),
				TTL:    uint32(j.RSTTL),
			}
			rsMap[j.RSID] = rs
			recordSets = append(recordSets, rs)
		}
		if j.RecValue.Valid {
			rs.Records = append(rs.Records, domain.Record{Value: j.RecValue.String})
		}
	}

	return zone, recordSets, nil
}
