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

func zoneToRow(z *domain.Zone) *zoneRow {
	return &zoneRow{
		ID:            string(z.ID),
		TenantID:      string(z.TenantID),
		Name:          z.Name,
		Status:        string(z.Status),
		SOASerial:     int64(z.SOASerial),
		SOAPrimaryNS:  z.SOA.PrimaryNS,
		SOAAdminEmail: z.SOA.AdminEmail,
		SOARefresh:    int(z.SOA.Refresh),
		SOARetry:      int(z.SOA.Retry),
		SOAExpire:     int(z.SOA.Expire),
		SOAMinimumTTL: int(z.SOA.MinimumTTL),
		Version:       z.Version,
		CreatedAt:     z.CreatedAt,
		UpdatedAt:     z.UpdatedAt,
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
	if zone.SOASerial == 0 {
		zone.SOASerial = zone.IncrementSerial(now)
	}

	exec := getExecutor(ctx, r.db)
	row := zoneToRow(zone)
	_, err := sqlx.NamedExecContext(ctx, exec,
		`INSERT INTO zones (id, tenant_id, name, status, soa_serial, soa_primary_ns, soa_admin_email, soa_refresh, soa_retry, soa_expire, soa_minimum_ttl, version, created_at, updated_at)
		 VALUES (:id, :tenant_id, :name, :status, :soa_serial, :soa_primary_ns, :soa_admin_email, :soa_refresh, :soa_retry, :soa_expire, :soa_minimum_ttl, :version, :created_at, :updated_at)`,
		row)
	if err != nil {
		return fmt.Errorf("failed to create zone: %w", err)
	}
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

func (r *ZoneRepository) GetByName(ctx context.Context, name string) (*domain.Zone, error) {
	exec := getExecutor(ctx, r.db)
	var row zoneRow
	err := sqlx.GetContext(ctx, exec, &row,
		`SELECT `+zoneColumns+` FROM zones WHERE name = $1`, name)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get zone by name: %w", err)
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

func (r *ZoneRepository) Update(ctx context.Context, zone *domain.Zone) error {
	zone.UpdatedAt = time.Now()
	exec := getExecutor(ctx, r.db)
	row := zoneToRow(zone)
	result, err := sqlx.NamedExecContext(ctx, exec,
		`UPDATE zones SET
			name = :name, status = :status,
			soa_primary_ns = :soa_primary_ns, soa_admin_email = :soa_admin_email,
			soa_refresh = :soa_refresh, soa_retry = :soa_retry,
			soa_expire = :soa_expire, soa_minimum_ttl = :soa_minimum_ttl,
			version = version + 1, updated_at = :updated_at
		 WHERE id = :id AND version = :version`,
		row)
	if err != nil {
		return fmt.Errorf("failed to update zone: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrVersionConflict
	}
	zone.Version++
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
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *ZoneRepository) GetZoneWithRecords(ctx context.Context, zoneName string) (*domain.Zone, []*domain.RecordSet, error) {
	exec := getExecutor(ctx, r.db)

	var zRow zoneRow
	err := sqlx.GetContext(ctx, exec, &zRow,
		`SELECT `+zoneColumns+` FROM zones WHERE name = $1 AND status = 'ACTIVE'`, zoneName)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, domain.ErrNotFound
		}
		return nil, nil, fmt.Errorf("failed to get zone: %w", err)
	}

	type rsWithRecord struct {
		RSID      string         `db:"rs_id"`
		RSName    string         `db:"rs_name"`
		RSType    string         `db:"rs_type"`
		RSTTL     int            `db:"rs_ttl"`
		RecValue  sql.NullString `db:"rec_value"`
		RecPrio   sql.NullInt16  `db:"rec_priority"`
	}

	var joined []rsWithRecord
	err = sqlx.SelectContext(ctx, exec, &joined,
		`SELECT rs.id AS rs_id, rs.name AS rs_name, rs.type AS rs_type, rs.ttl AS rs_ttl,
		        rec.value AS rec_value, rec.priority AS rec_priority
		 FROM record_sets rs
		 LEFT JOIN records rec ON rec.record_set_id = rs.id
		 WHERE rs.zone_id = $1
		 ORDER BY rs.name, rs.type, rec.value`, string(zRow.ID))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get zone records: %w", err)
	}

	rsMap := make(map[string]*domain.RecordSet)
	var rsOrder []string
	for _, j := range joined {
		key := j.RSID
		rs, exists := rsMap[key]
		if !exists {
			rs = &domain.RecordSet{
				ID:     domain.RecordSetID(j.RSID),
				ZoneID: domain.ZoneID(zRow.ID),
				Name:   j.RSName,
				Type:   domain.RRType(j.RSType),
				TTL:    uint32(j.RSTTL),
			}
			rsMap[key] = rs
			rsOrder = append(rsOrder, key)
		}
		if j.RecValue.Valid {
			rec := domain.Record{Value: j.RecValue.String}
			if j.RecPrio.Valid {
				p := uint16(j.RecPrio.Int16)
				rec.Priority = &p
			}
			rs.Records = append(rs.Records, rec)
		}
	}

	recordSets := make([]*domain.RecordSet, len(rsOrder))
	for i, key := range rsOrder {
		recordSets[i] = rsMap[key]
	}

	return zRow.toDomain(), recordSets, nil
}

func (r *ZoneRepository) IncrementSerialAndVersion(ctx context.Context, id domain.ZoneID, newSerial uint32) error {
	exec := getExecutor(ctx, r.db)
	result, err := exec.ExecContext(ctx,
		`UPDATE zones SET soa_serial = $1, version = version + 1, updated_at = NOW() WHERE id = $2`,
		int64(newSerial), string(id))
	if err != nil {
		return fmt.Errorf("failed to increment serial: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
