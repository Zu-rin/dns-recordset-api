package repository

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

// Deleted tenants are kept as rows but behave as not found.
type TenantRepository interface {
	Create(ctx context.Context, tenant *domain.Tenant) error
	GetByID(ctx context.Context, id domain.TenantID) (*domain.Tenant, error)
	List(ctx context.Context, offset, limit int) ([]*domain.Tenant, int64, error)
	Update(ctx context.Context, tenant *domain.Tenant) error
	// Delete marks the tenant deleted.
	Delete(ctx context.Context, id domain.TenantID) error

	// LockForUpdate and LockForShare lock a tenant that is not deleted until the
	// transaction ends. Zone creation takes the share lock and tenant deletion the
	// update lock, so a tenant is never deleted while one of its zones is being created.
	LockForUpdate(ctx context.Context, id domain.TenantID) error
	LockForShare(ctx context.Context, id domain.TenantID) error

	// EnsureAdmin creates the tenant as admin, or overwrites name, description and is_admin
	// of the tenant with the same ID. A deleted tenant is restored.
	EnsureAdmin(ctx context.Context, tenant *domain.Tenant) error
}
