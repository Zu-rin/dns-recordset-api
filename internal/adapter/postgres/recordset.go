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

type recordSetRow struct {
	ID        string    `db:"id"`
	ZoneID    string    `db:"zone_id"`
	Name      string    `db:"name"`
	Type      string    `db:"type"`
	TTL       int       `db:"ttl"`
	Version   int64     `db:"version"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

func (r *recordSetRow) toDomain(records []domain.Record) *domain.RecordSet {
	return &domain.RecordSet{
		ID:        domain.RecordSetID(r.ID),
		ZoneID:    domain.ZoneID(r.ZoneID),
		Name:      r.Name,
		Type:      domain.RRType(r.Type),
		TTL:       uint32(r.TTL),
		Records:   records,
		Version:   r.Version,
		CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt,
	}
}

const recordSetColumns = `id, zone_id, name, type, ttl, version, created_at, updated_at`

type RecordSetRepository struct {
	db *sqlx.DB
}

func NewRecordSetRepository(db *sqlx.DB) *RecordSetRepository {
	return &RecordSetRepository{db: db}
}

func (r *RecordSetRepository) Create(ctx context.Context, rs *domain.RecordSet) error {
	if rs.ID == "" {
		rs.ID = domain.RecordSetID(uuid.Must(uuid.NewV7()).String())
	}
	now := time.Now()
	rs.CreatedAt = now
	rs.UpdatedAt = now
	rs.Version = 1

	exec := getExecutor(ctx, r.db)
	_, err := sqlx.NamedExecContext(ctx, exec,
		`INSERT INTO record_sets (`+recordSetColumns+`)
		 VALUES (:id, :zone_id, :name, :type, :ttl, :version, :created_at, :updated_at)`,
		&recordSetRow{
			ID:        string(rs.ID),
			ZoneID:    string(rs.ZoneID),
			Name:      rs.Name,
			Type:      string(rs.Type),
			TTL:       int(rs.TTL),
			Version:   rs.Version,
			CreatedAt: rs.CreatedAt,
			UpdatedAt: rs.UpdatedAt,
		})
	if err != nil {
		return wrapWriteErr("failed to create record set", err)
	}

	return r.insertRecords(ctx, exec, rs.ID, rs.Records)
}

func (r *RecordSetRepository) insertRecords(ctx context.Context, exec sqlx.ExtContext, rsID domain.RecordSetID, records []domain.Record) error {
	for _, rec := range records {
		if _, err := exec.ExecContext(ctx,
			`INSERT INTO records (id, record_set_id, value) VALUES ($1, $2, $3)`,
			uuid.Must(uuid.NewV7()).String(), string(rsID), rec.Value); err != nil {
			return wrapWriteErr("failed to insert record", err)
		}
	}
	return nil
}

func (r *RecordSetRepository) GetByID(ctx context.Context, id domain.RecordSetID) (*domain.RecordSet, error) {
	exec := getExecutor(ctx, r.db)

	var row recordSetRow
	err := sqlx.GetContext(ctx, exec, &row,
		`SELECT `+recordSetColumns+` FROM record_sets WHERE id = $1`, string(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get record set: %w", err)
	}

	records, err := r.getRecords(ctx, exec, []string{row.ID})
	if err != nil {
		return nil, err
	}
	return row.toDomain(records[row.ID]), nil
}

// getRecords loads the records of several record sets in one query, keyed by record set ID.
func (r *RecordSetRepository) getRecords(ctx context.Context, exec sqlx.ExtContext, rsIDs []string) (map[string][]domain.Record, error) {
	result := make(map[string][]domain.Record, len(rsIDs))
	if len(rsIDs) == 0 {
		return result, nil
	}

	var rows []struct {
		RecordSetID string `db:"record_set_id"`
		Value       string `db:"value"`
	}
	if err := sqlx.SelectContext(ctx, exec, &rows,
		`SELECT record_set_id, value FROM records WHERE record_set_id = ANY($1::uuid[]) ORDER BY value`,
		rsIDs); err != nil {
		return nil, fmt.Errorf("failed to get records: %w", err)
	}

	for _, row := range rows {
		result[row.RecordSetID] = append(result[row.RecordSetID], domain.Record{Value: row.Value})
	}
	return result, nil
}

func (r *RecordSetRepository) ListByZone(ctx context.Context, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error) {
	exec := getExecutor(ctx, r.db)

	var total int64
	if err := sqlx.GetContext(ctx, exec, &total,
		`SELECT COUNT(*) FROM record_sets WHERE zone_id = $1`, string(zoneID)); err != nil {
		return nil, 0, fmt.Errorf("failed to count record sets: %w", err)
	}

	var rows []recordSetRow
	if err := sqlx.SelectContext(ctx, exec, &rows,
		`SELECT `+recordSetColumns+` FROM record_sets WHERE zone_id = $1 ORDER BY name, type LIMIT $2 OFFSET $3`,
		string(zoneID), limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list record sets: %w", err)
	}

	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	records, err := r.getRecords(ctx, exec, ids)
	if err != nil {
		return nil, 0, err
	}

	result := make([]*domain.RecordSet, len(rows))
	for i, row := range rows {
		result[i] = row.toDomain(records[row.ID])
	}
	return result, total, nil
}

func (r *RecordSetRepository) Update(ctx context.Context, rs *domain.RecordSet) error {
	exec := getExecutor(ctx, r.db)
	err := exec.QueryRowxContext(ctx,
		`UPDATE record_sets SET ttl = $1, version = version + 1, updated_at = NOW()
		 WHERE id = $2 AND version = $3
		 RETURNING version, updated_at`,
		int(rs.TTL), string(rs.ID), rs.Version,
	).Scan(&rs.Version, &rs.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrVersionConflict
		}
		return fmt.Errorf("failed to update record set: %w", err)
	}

	if _, err := exec.ExecContext(ctx,
		`DELETE FROM records WHERE record_set_id = $1`, string(rs.ID)); err != nil {
		return fmt.Errorf("failed to delete existing records: %w", err)
	}
	return r.insertRecords(ctx, exec, rs.ID, rs.Records)
}

func (r *RecordSetRepository) Delete(ctx context.Context, id domain.RecordSetID) error {
	exec := getExecutor(ctx, r.db)
	result, err := exec.ExecContext(ctx,
		`DELETE FROM record_sets WHERE id = $1`, string(id))
	if err != nil {
		return fmt.Errorf("failed to delete record set: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}
