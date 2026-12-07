package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/Zu-rin/dns-recordset-api/internal/api"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

func (s *Server) ListZones(ctx echo.Context, params api.ListZonesParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())
	offset, limit := paginationDefaults(params.Offset, params.Limit)

	zones, total, err := s.zoneSvc.List(ctx.Request().Context(), tenantID, offset, limit)
	if err != nil {
		return writeErr(ctx, err)
	}

	items := make([]api.ZoneResponse, len(zones))
	for i, z := range zones {
		items[i] = zoneToResponse(z)
	}
	return ctx.JSON(http.StatusOK, api.ZoneListResponse{
		Zones:      items,
		TotalCount: total,
		Offset:     offset,
		Limit:      limit,
	})
}

func (s *Server) CreateZone(ctx echo.Context, params api.CreateZoneParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	var req api.CreateZoneRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "invalid request body"})
	}

	zone := &domain.Zone{
		Name: req.Name,
		SOA: domain.SOAParams{
			PrimaryNS:  "ns1.dnsservice.example.",
			AdminEmail: "admin.dnsservice.example.",
			Refresh:    3600,
			Retry:      900,
			Expire:     604800,
			MinimumTTL: 300,
		},
	}
	if req.Soa != nil {
		applySOAParams(&zone.SOA, req.Soa)
	}

	if err := s.zoneSvc.Create(ctx.Request().Context(), tenantID, zone); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusCreated, zoneToResponse(zone))
}

func (s *Server) GetZone(ctx echo.Context, zoneID api.ZoneID, params api.GetZoneParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	zone, err := s.zoneSvc.GetByID(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String()))
	if err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusOK, zoneToResponse(zone))
}

func (s *Server) UpdateZone(ctx echo.Context, zoneID api.ZoneID, params api.UpdateZoneParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	var req api.UpdateZoneRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "invalid request body"})
	}

	existing, err := s.zoneSvc.GetByID(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String()))
	if err != nil {
		return writeErr(ctx, err)
	}

	if req.Soa != nil {
		applySOAParams(&existing.SOA, req.Soa)
	}
	existing.Version = req.Version

	if err := s.zoneSvc.Update(ctx.Request().Context(), tenantID, existing); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusOK, zoneToResponse(existing))
}

func (s *Server) DeleteZone(ctx echo.Context, zoneID api.ZoneID, params api.DeleteZoneParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	if err := s.zoneSvc.Delete(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String())); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.NoContent(http.StatusNoContent)
}

func (s *Server) ListAllZones(ctx echo.Context, params api.ListAllZonesParams) error {
	offset, limit := paginationDefaults(params.Offset, params.Limit)

	zones, total, err := s.zoneSvc.ListAll(ctx.Request().Context(), offset, limit)
	if err != nil {
		return writeErr(ctx, err)
	}

	items := make([]api.ZoneResponse, len(zones))
	for i, z := range zones {
		items[i] = zoneToResponse(z)
	}
	return ctx.JSON(http.StatusOK, api.ZoneListResponse{
		Zones:      items,
		TotalCount: total,
		Offset:     offset,
		Limit:      limit,
	})
}

func zoneToResponse(z *domain.Zone) api.ZoneResponse {
	soaSerial := int64(z.SOASerial)
	return api.ZoneResponse{
		Id:        parseUUID(string(z.ID)),
		TenantId:  parseUUID(string(z.TenantID)),
		Name:      z.Name,
		Status:    api.ZoneResponseStatus(z.Status),
		SoaSerial: soaSerial,
		Soa: api.SOAParams{
			PrimaryNs:  &z.SOA.PrimaryNS,
			AdminEmail: &z.SOA.AdminEmail,
			Refresh:    intPtr(int32(z.SOA.Refresh)),
			Retry:      intPtr(int32(z.SOA.Retry)),
			Expire:     intPtr(int32(z.SOA.Expire)),
			MinimumTtl: intPtr(int32(z.SOA.MinimumTTL)),
		},
		Version:   z.Version,
		CreatedAt: z.CreatedAt,
		UpdatedAt: z.UpdatedAt,
	}
}

func applySOAParams(soa *domain.SOAParams, d *api.SOAParams) {
	if d.PrimaryNs != nil {
		soa.PrimaryNS = *d.PrimaryNs
	}
	if d.AdminEmail != nil {
		soa.AdminEmail = *d.AdminEmail
	}
	if d.Refresh != nil {
		soa.Refresh = uint32(*d.Refresh)
	}
	if d.Retry != nil {
		soa.Retry = uint32(*d.Retry)
	}
	if d.Expire != nil {
		soa.Expire = uint32(*d.Expire)
	}
	if d.MinimumTtl != nil {
		soa.MinimumTTL = uint32(*d.MinimumTtl)
	}
}

func intPtr(v int32) *int32 {
	return &v
}
