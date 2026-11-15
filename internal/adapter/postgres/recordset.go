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
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

type recordRow struct {
	ID          string         `db:"id"`
	RecordSetID string         `db:"record_set_id"`
	Value       string         `db:"value"`
	Priority    sql.NullInt16  `db:"priority"`
}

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
	if rs.TTL == 0 {
		rs.TTL = 300
	}

	exec := getExecutor(ctx, r.db)
	_, err := sqlx.NamedExecContext(ctx, exec,
		`INSERT INTO record_sets (id, zone_id, name, type, ttl, created_at, updated_at)
		 VALUES (:id, :zone_id, :name, :type, :ttl, :created_at, :updated_at)`,
		&recordSetRow{
			ID:        string(rs.ID),
			ZoneID:    string(rs.ZoneID),
			Name:      rs.Name,
			Type:      string(rs.Type),
			TTL:       int(rs.TTL),
			CreatedAt: rs.CreatedAt,
			UpdatedAt: rs.UpdatedAt,
		})
	if err != nil {
		return fmt.Errorf("failed to create record set: %w", err)
	}

	for _, rec := range rs.Records {
		if err := r.insertRecord(ctx, exec, string(rs.ID), rec); err != nil {
			return err
		}
	}

	return nil
}

func (r *RecordSetRepository) insertRecord(ctx context.Context, exec sqlx.ExtContext, rsID string, rec domain.Record) error {
	id := uuid.Must(uuid.NewV7()).String()
	var priority sql.NullInt16
	if rec.Priority != nil {
		priority = sql.NullInt16{Int16: int16(*rec.Priority), Valid: true}
	}

	_, err := sqlx.NamedExecContext(ctx, exec,
		`INSERT INTO records (id, record_set_id, value, priority)
		 VALUES (:id, :record_set_id, :value, :priority)`,
		&recordRow{
			ID:          id,
			RecordSetID: rsID,
			Value:       rec.Value,
			Priority:    priority,
		})
	if err != nil {
		return fmt.Errorf("failed to insert record: %w", err)
	}
	return nil
}

func (r *RecordSetRepository) GetByID(ctx context.Context, id domain.RecordSetID) (*domain.RecordSet, error) {
	exec := getExecutor(ctx, r.db)

	var rsRow recordSetRow
	err := sqlx.GetContext(ctx, exec, &rsRow,
		`SELECT id, zone_id, name, type, ttl, created_at, updated_at FROM record_sets WHERE id = $1`, string(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get record set: %w", err)
	}

	records, err := r.getRecords(ctx, exec, string(id))
	if err != nil {
		return nil, err
	}

	return &domain.RecordSet{
		ID:        domain.RecordSetID(rsRow.ID),
		ZoneID:    domain.ZoneID(rsRow.ZoneID),
		Name:      rsRow.Name,
		Type:      domain.RRType(rsRow.Type),
		TTL:       uint32(rsRow.TTL),
		Records:   records,
		CreatedAt: rsRow.CreatedAt,
		UpdatedAt: rsRow.UpdatedAt,
	}, nil
}

func (r *RecordSetRepository) getRecords(ctx context.Context, exec sqlx.ExtContext, rsID string) ([]domain.Record, error) {
	var rows []recordRow
	if err := sqlx.SelectContext(ctx, exec, &rows,
		`SELECT id, record_set_id, value, priority FROM records WHERE record_set_id = $1 ORDER BY value`,
		rsID); err != nil {
		return nil, fmt.Errorf("failed to get records: %w", err)
	}

	records := make([]domain.Record, len(rows))
	for i, row := range rows {
		records[i] = domain.Record{Value: row.Value}
		if row.Priority.Valid {
			p := uint16(row.Priority.Int16)
			records[i].Priority = &p
		}
	}
	return records, nil
}

func (r *RecordSetRepository) ListByZone(ctx context.Context, zoneID domain.ZoneID, offset, limit int) ([]*domain.RecordSet, int64, error) {
	exec := getExecutor(ctx, r.db)

	var total int64
	if err := sqlx.GetContext(ctx, exec, &total,
		`SELECT COUNT(*) FROM record_sets WHERE zone_id = $1`, string(zoneID)); err != nil {
		return nil, 0, fmt.Errorf("failed to count record sets: %w", err)
	}

	var rsRows []recordSetRow
	if err := sqlx.SelectContext(ctx, exec, &rsRows,
		`SELECT id, zone_id, name, type, ttl, created_at, updated_at FROM record_sets WHERE zone_id = $1 ORDER BY name, type LIMIT $2 OFFSET $3`,
		string(zoneID), limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list record sets: %w", err)
	}

	result := make([]*domain.RecordSet, len(rsRows))
	for i, rsRow := range rsRows {
		records, err := r.getRecords(ctx, exec, rsRow.ID)
		if err != nil {
			return nil, 0, err
		}
		result[i] = &domain.RecordSet{
			ID:        domain.RecordSetID(rsRow.ID),
			ZoneID:    domain.ZoneID(rsRow.ZoneID),
			Name:      rsRow.Name,
			Type:      domain.RRType(rsRow.Type),
			TTL:       uint32(rsRow.TTL),
			Records:   records,
			CreatedAt: rsRow.CreatedAt,
			UpdatedAt: rsRow.UpdatedAt,
		}
	}
	return result, total, nil
}

func (r *RecordSetRepository) Update(ctx context.Context, rs *domain.RecordSet) error {
	rs.UpdatedAt = time.Now()
	exec := getExecutor(ctx, r.db)
	result, err := sqlx.NamedExecContext(ctx, exec,
		`UPDATE record_sets SET name = :name, type = :type, ttl = :ttl, updated_at = :updated_at WHERE id = :id`,
		&recordSetRow{
			ID:        string(rs.ID),
			Name:      rs.Name,
			Type:      string(rs.Type),
			TTL:       int(rs.TTL),
			UpdatedAt: rs.UpdatedAt,
		})
	if err != nil {
		return fmt.Errorf("failed to update record set: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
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

func (r *RecordSetRepository) ReplaceRecords(ctx context.Context, recordSetID domain.RecordSetID, records []domain.Record) error {
	exec := getExecutor(ctx, r.db)

	// Delete existing records
	if _, err := exec.ExecContext(ctx,
		`DELETE FROM records WHERE record_set_id = $1`, string(recordSetID)); err != nil {
		return fmt.Errorf("failed to delete existing records: %w", err)
	}

	// Insert new records
	for _, rec := range records {
		if err := r.insertRecord(ctx, exec, string(recordSetID), rec); err != nil {
			return err
		}
	}

	// Update record_set updated_at
	if _, err := exec.ExecContext(ctx,
		`UPDATE record_sets SET updated_at = NOW() WHERE id = $1`, string(recordSetID)); err != nil {
		return fmt.Errorf("failed to update record set timestamp: %w", err)
	}

	return nil
}
