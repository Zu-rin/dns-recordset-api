package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/Zu-rin/dns-recordset-api/internal/api"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

func (s *Server) ListTenants(ctx echo.Context, params api.ListTenantsParams) error {
	offset, limit := paginationDefaults(params.Offset, params.Limit)
	tenants, total, err := s.tenantSvc.List(ctx.Request().Context(), offset, limit)
	if err != nil {
		return writeErr(ctx, err)
	}

	items := make([]api.TenantResponse, len(tenants))
	for i, t := range tenants {
		items[i] = tenantToResponse(t)
	}
	return ctx.JSON(http.StatusOK, api.TenantListResponse{
		Tenants:    items,
		TotalCount: total,
		Offset:     offset,
		Limit:      limit,
	})
}

func (s *Server) CreateTenant(ctx echo.Context, params api.CreateTenantParams) error {
	var req api.CreateTenantRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "invalid request body"})
	}

	desc := ""
	if req.Description != nil {
		desc = *req.Description
	}
	isAdmin := false
	if req.IsAdmin != nil {
		isAdmin = *req.IsAdmin
	}

	tenant := &domain.Tenant{
		Name:        req.Name,
		Description: desc,
		IsAdmin:     isAdmin,
	}
	if err := s.tenantSvc.Create(ctx.Request().Context(), tenant); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusCreated, tenantToResponse(tenant))
}

func (s *Server) GetTenant(ctx echo.Context, tenantID api.TenantID, params api.GetTenantParams) error {
	tenant, err := s.tenantSvc.GetByID(ctx.Request().Context(), domain.TenantID(tenantID.String()))
	if err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusOK, tenantToResponse(tenant))
}

func (s *Server) UpdateTenant(ctx echo.Context, tenantID api.TenantID, params api.UpdateTenantParams) error {
	existing, err := s.tenantSvc.GetByID(ctx.Request().Context(), domain.TenantID(tenantID.String()))
	if err != nil {
		return writeErr(ctx, err)
	}

	var req api.UpdateTenantRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "invalid request body"})
	}

	if req.Name != nil {
		existing.Name = *req.Name
	}
	if req.Description != nil {
		existing.Description = *req.Description
	}
	if req.IsAdmin != nil {
		existing.IsAdmin = *req.IsAdmin
	}

	if err := s.tenantSvc.Update(ctx.Request().Context(), existing); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusOK, tenantToResponse(existing))
}

func (s *Server) DeleteTenant(ctx echo.Context, tenantID api.TenantID, params api.DeleteTenantParams) error {
	if err := s.tenantSvc.Delete(ctx.Request().Context(), domain.TenantID(tenantID.String())); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.NoContent(http.StatusNoContent)
}

func tenantToResponse(t *domain.Tenant) api.TenantResponse {
	return api.TenantResponse{
		Id:          parseUUID(string(t.ID)),
		Name:        t.Name,
		Description: t.Description,
		IsAdmin:     t.IsAdmin,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
}
