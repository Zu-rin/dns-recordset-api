package usecase

import (
	"context"
	"fmt"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

type TenantUseCase struct {
	tenantRepo repository.TenantRepository
}

func NewTenantUseCase(tenantRepo repository.TenantRepository) *TenantUseCase {
	return &TenantUseCase{tenantRepo: tenantRepo}
}

func (u *TenantUseCase) Create(ctx context.Context, tenant *domain.Tenant) error {
	return u.tenantRepo.Create(ctx, tenant)
}

func (u *TenantUseCase) GetByID(ctx context.Context, id domain.TenantID) (*domain.Tenant, error) {
	return u.tenantRepo.GetByID(ctx, id)
}

func (u *TenantUseCase) List(ctx context.Context, offset, limit int) ([]*domain.Tenant, int64, error) {
	return u.tenantRepo.List(ctx, offset, limit)
}

func (u *TenantUseCase) Update(ctx context.Context, tenant *domain.Tenant) error {
	return u.tenantRepo.Update(ctx, tenant)
}

func (u *TenantUseCase) Delete(ctx context.Context, id domain.TenantID) error {
	return u.tenantRepo.Delete(ctx, id)
}

// EnsureAdmins registers the configured admin tenants. Tenants that are admin in the DB but not listed stay unchanged.
func (u *TenantUseCase) EnsureAdmins(ctx context.Context, tenants []*domain.Tenant) error {
	for _, t := range tenants {
		if err := u.tenantRepo.EnsureAdmin(ctx, t); err != nil {
			return fmt.Errorf("admin tenant %q: %w", t.Name, err)
		}
	}
	return nil
}
