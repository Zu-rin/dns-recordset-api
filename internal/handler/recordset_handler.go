package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/Zu-rin/dns-recordset-api/internal/api"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/service"
)

func (s *Server) ListRecordSets(ctx echo.Context, zoneID api.ZoneID, params api.ListRecordSetsParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())
	offset, limit := paginationDefaults(params.Offset, params.Limit)

	recordSets, total, err := s.recordSetSvc.List(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String()), offset, limit)
	if err != nil {
		return writeErr(ctx, err)
	}

	items := make([]api.RecordSetResponse, len(recordSets))
	for i, rs := range recordSets {
		items[i] = recordSetToResponse(rs)
	}
	return ctx.JSON(http.StatusOK, api.RecordSetListResponse{
		RecordSets: items,
		TotalCount: total,
		Offset:     offset,
		Limit:      limit,
	})
}

func (s *Server) CreateRecordSet(ctx echo.Context, zoneID api.ZoneID, params api.CreateRecordSetParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	var req api.CreateRecordSetRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "invalid request body"})
	}

	ttl := uint32(300)
	if req.Ttl != nil {
		if *req.Ttl < 0 {
			return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "ttl must not be negative"})
		}
		ttl = uint32(*req.Ttl)
	}

	rs := &domain.RecordSet{
		Name:    req.Name,
		Type:    domain.RRType(req.Type),
		TTL:     ttl,
		Records: toDomainRecords(req.Records),
	}

	if err := s.recordSetSvc.Create(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String()), rs); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusCreated, recordSetToResponse(rs))
}

func (s *Server) GetRecordSet(ctx echo.Context, zoneID api.ZoneID, recordSetID api.RecordSetID, params api.GetRecordSetParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	rs, err := s.recordSetSvc.GetByID(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String()), domain.RecordSetID(recordSetID.String()))
	if err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusOK, recordSetToResponse(rs))
}

func (s *Server) UpdateRecordSet(ctx echo.Context, zoneID api.ZoneID, recordSetID api.RecordSetID, params api.UpdateRecordSetParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	var req api.UpdateRecordSetRequest
	if err := ctx.Bind(&req); err != nil {
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "invalid request body"})
	}

	in := service.UpdateRecordSetInput{
		ID:      domain.RecordSetID(recordSetID.String()),
		Records: toDomainRecords(req.Records),
		Version: req.Version,
	}
	if req.Ttl != nil {
		if *req.Ttl < 0 {
			return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: "ttl must not be negative"})
		}
		ttl := uint32(*req.Ttl)
		in.TTL = &ttl
	}

	rs, err := s.recordSetSvc.Update(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String()), in)
	if err != nil {
		return writeErr(ctx, err)
	}
	return ctx.JSON(http.StatusOK, recordSetToResponse(rs))
}

func (s *Server) DeleteRecordSet(ctx echo.Context, zoneID api.ZoneID, recordSetID api.RecordSetID, params api.DeleteRecordSetParams) error {
	tenantID := domain.TenantID(params.XTenantID.String())

	if err := s.recordSetSvc.Delete(ctx.Request().Context(), tenantID, domain.ZoneID(zoneID.String()), domain.RecordSetID(recordSetID.String())); err != nil {
		return writeErr(ctx, err)
	}
	return ctx.NoContent(http.StatusNoContent)
}

func toDomainRecords(in []api.Record) []domain.Record {
	records := make([]domain.Record, len(in))
	for i, r := range in {
		records[i] = domain.Record{Value: r.Value}
	}
	return records
}

func recordSetToResponse(rs *domain.RecordSet) api.RecordSetResponse {
	records := make([]api.Record, len(rs.Records))
	for i, r := range rs.Records {
		records[i] = api.Record{Value: r.Value}
	}
	return api.RecordSetResponse{
		Id:        parseUUID(string(rs.ID)),
		ZoneId:    parseUUID(string(rs.ZoneID)),
		Name:      rs.Name,
		Type:      string(rs.Type),
		Ttl:       int32(rs.TTL),
		Records:   records,
		Version:   rs.Version,
		CreatedAt: rs.CreatedAt,
		UpdatedAt: rs.UpdatedAt,
	}
}
