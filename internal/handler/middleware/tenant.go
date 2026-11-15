package middleware

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

// AdminOnlyMiddleware verifies the tenant specified by X-Tenant-ID is a super admin.
// This is applied as operation-level middleware for admin routes.
func AdminOnlyMiddleware(tenantRepo repository.TenantRepository) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			tenantID := c.Request().Header.Get("X-Tenant-ID")
			if tenantID == "" {
				return c.JSON(http.StatusBadRequest, map[string]string{"error": "X-Tenant-ID header required"})
			}
			tenant, err := tenantRepo.GetByID(c.Request().Context(), domain.TenantID(tenantID))
			if err != nil {
				return c.JSON(http.StatusUnauthorized, map[string]string{"error": "tenant not found"})
			}
			if !tenant.IsAdmin {
				return c.JSON(http.StatusForbidden, map[string]string{"error": "admin access required"})
			}
			return next(c)
		}
	}
}
