package repository

import (
	"context"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

type TenantRepository interface {
	Create(ctx context.Context, tenant *domain.Tenant) error
	GetByID(ctx context.Context, id domain.TenantID) (*domain.Tenant, error)
	List(ctx context.Context, offset, limit int) ([]*domain.Tenant, int64, error)
	Update(ctx context.Context, tenant *domain.Tenant) error
	Delete(ctx context.Context, id domain.TenantID) error
	// EnsureAdmin creates the tenant as admin, or overwrites name, description and is_admin of the tenant with the same ID.
	EnsureAdmin(ctx context.Context, tenant *domain.Tenant) error
}
