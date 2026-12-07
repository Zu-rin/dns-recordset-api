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

type tenantRow struct {
	ID          string    `db:"id"`
	Name        string    `db:"name"`
	Description string    `db:"description"`
	IsAdmin     bool      `db:"is_admin"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

func (r *tenantRow) toDomain() *domain.Tenant {
	return &domain.Tenant{
		ID:          domain.TenantID(r.ID),
		Name:        r.Name,
		Description: r.Description,
		IsAdmin:     r.IsAdmin,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}

type TenantRepository struct {
	db *sqlx.DB
}

func NewTenantRepository(db *sqlx.DB) *TenantRepository {
	return &TenantRepository{db: db}
}

func (r *TenantRepository) Create(ctx context.Context, tenant *domain.Tenant) error {
	if tenant.ID == "" {
		tenant.ID = domain.TenantID(uuid.Must(uuid.NewV7()).String())
	}
	now := time.Now()
	tenant.CreatedAt = now
	tenant.UpdatedAt = now

	exec := getExecutor(ctx, r.db)
	_, err := sqlx.NamedExecContext(ctx, exec,
		`INSERT INTO tenants (id, name, description, is_admin, created_at, updated_at)
		 VALUES (:id, :name, :description, :is_admin, :created_at, :updated_at)`,
		&tenantRow{
			ID:          string(tenant.ID),
			Name:        tenant.Name,
			Description: tenant.Description,
			IsAdmin:     tenant.IsAdmin,
			CreatedAt:   tenant.CreatedAt,
			UpdatedAt:   tenant.UpdatedAt,
		})
	if err != nil {
		return wrapWriteErr("failed to create tenant", err)
	}
	return nil
}

func (r *TenantRepository) GetByID(ctx context.Context, id domain.TenantID) (*domain.Tenant, error) {
	exec := getExecutor(ctx, r.db)
	var row tenantRow
	err := sqlx.GetContext(ctx, exec, &row,
		`SELECT id, name, description, is_admin, created_at, updated_at FROM tenants WHERE id = $1 AND deleted_at IS NULL`, string(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("failed to get tenant: %w", err)
	}
	return row.toDomain(), nil
}

func (r *TenantRepository) List(ctx context.Context, offset, limit int) ([]*domain.Tenant, int64, error) {
	exec := getExecutor(ctx, r.db)

	var total int64
	if err := sqlx.GetContext(ctx, exec, &total, `SELECT COUNT(*) FROM tenants WHERE deleted_at IS NULL`); err != nil {
		return nil, 0, fmt.Errorf("failed to count tenants: %w", err)
	}

	var rows []tenantRow
	if err := sqlx.SelectContext(ctx, exec, &rows,
		`SELECT id, name, description, is_admin, created_at, updated_at FROM tenants WHERE deleted_at IS NULL ORDER BY created_at LIMIT $1 OFFSET $2`,
		limit, offset); err != nil {
		return nil, 0, fmt.Errorf("failed to list tenants: %w", err)
	}

	tenants := make([]*domain.Tenant, len(rows))
	for i, row := range rows {
		tenants[i] = row.toDomain()
	}
	return tenants, total, nil
}

func (r *TenantRepository) Update(ctx context.Context, tenant *domain.Tenant) error {
	tenant.UpdatedAt = time.Now()
	exec := getExecutor(ctx, r.db)
	result, err := sqlx.NamedExecContext(ctx, exec,
		`UPDATE tenants SET name = :name, description = :description, is_admin = :is_admin, updated_at = :updated_at
		 WHERE id = :id AND deleted_at IS NULL`,
		&tenantRow{
			ID:          string(tenant.ID),
			Name:        tenant.Name,
			Description: tenant.Description,
			IsAdmin:     tenant.IsAdmin,
			UpdatedAt:   tenant.UpdatedAt,
		})
	if err != nil {
		return wrapWriteErr("failed to update tenant", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *TenantRepository) Delete(ctx context.Context, id domain.TenantID) error {
	exec := getExecutor(ctx, r.db)
	result, err := exec.ExecContext(ctx,
		`UPDATE tenants SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL`,
		string(id))
	if err != nil {
		return fmt.Errorf("failed to delete tenant: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *TenantRepository) EnsureAdmin(ctx context.Context, tenant *domain.Tenant) error {
	exec := getExecutor(ctx, r.db)
	_, err := exec.ExecContext(ctx,
		`INSERT INTO tenants (id, name, description, is_admin, created_at, updated_at)
		 VALUES ($1, $2, $3, TRUE, NOW(), NOW())
		 ON CONFLICT (id) DO UPDATE SET
		   name = EXCLUDED.name, description = EXCLUDED.description, is_admin = TRUE,
		   deleted_at = NULL, updated_at = NOW()`,
		string(tenant.ID), tenant.Name, tenant.Description)
	if err != nil {
		return wrapWriteErr("failed to ensure admin tenant", err)
	}
	return nil
}

func (r *TenantRepository) LockForUpdate(ctx context.Context, id domain.TenantID) error {
	return r.lock(ctx, id, "FOR UPDATE")
}

func (r *TenantRepository) LockForShare(ctx context.Context, id domain.TenantID) error {
	return r.lock(ctx, id, "FOR SHARE")
}

func (r *TenantRepository) lock(ctx context.Context, id domain.TenantID, mode string) error {
	var locked string
	err := sqlx.GetContext(ctx, getExecutor(ctx, r.db), &locked,
		`SELECT id FROM tenants WHERE id = $1 AND deleted_at IS NULL `+mode, string(id))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrNotFound
		}
		return fmt.Errorf("failed to lock tenant: %w", err)
	}
	return nil
}
