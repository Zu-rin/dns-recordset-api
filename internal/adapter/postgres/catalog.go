package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type CatalogRepository struct {
	db *sqlx.DB
}

func NewCatalogRepository(db *sqlx.DB) *CatalogRepository {
	return &CatalogRepository{db: db}
}

func (r *CatalogRepository) BumpSerial(ctx context.Context, now time.Time) (uint32, error) {
	exec := getExecutor(ctx, r.db)
	var serial int64
	if err := exec.QueryRowxContext(ctx,
		`UPDATE catalog SET soa_serial = `+nextSerialSQL("$1")+` RETURNING soa_serial`,
		now.Unix(),
	).Scan(&serial); err != nil {
		return 0, fmt.Errorf("failed to bump catalog serial: %w", err)
	}
	return uint32(serial), nil
}

func (r *CatalogRepository) GetSerial(ctx context.Context) (uint32, error) {
	var serial int64
	if err := sqlx.GetContext(ctx, getExecutor(ctx, r.db), &serial, `SELECT soa_serial FROM catalog`); err != nil {
		return 0, fmt.Errorf("failed to get catalog serial: %w", err)
	}
	return uint32(serial), nil
}

func (r *CatalogRepository) GetForTransfer(ctx context.Context) (uint32, []domain.CatalogMember, error) {
	// One snapshot, so the serial and the members always belong together.
	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return 0, nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var serial int64
	if err := sqlx.GetContext(ctx, tx, &serial, `SELECT soa_serial FROM catalog`); err != nil {
		return 0, nil, fmt.Errorf("failed to get catalog serial: %w", err)
	}

	var rows []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}
	if err := sqlx.SelectContext(ctx, tx, &rows,
		`SELECT id, name FROM zones WHERE status = 'ACTIVE' ORDER BY name`); err != nil {
		return 0, nil, fmt.Errorf("failed to list catalog members: %w", err)
	}

	members := make([]domain.CatalogMember, len(rows))
	for i, row := range rows {
		members[i] = domain.CatalogMember{ID: domain.ZoneID(row.ID), Name: row.Name}
	}
	return uint32(serial), members, nil
}
