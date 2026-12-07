package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/Zu-rin/dns-recordset-api/internal/api"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/service"
)

// Server implements api.ServerInterface.
type Server struct {
	tenantSvc    service.TenantService
	zoneSvc      service.ZoneService
	recordSetSvc service.RecordSetService
}

var _ api.ServerInterface = (*Server)(nil)

func NewServer(
	tenantSvc service.TenantService,
	zoneSvc service.ZoneService,
	recordSetSvc service.RecordSetService,
) *Server {
	return &Server{
		tenantSvc:    tenantSvc,
		zoneSvc:      zoneSvc,
		recordSetSvc: recordSetSvc,
	}
}

// ── helpers ──

func writeErr(ctx echo.Context, err error) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return ctx.JSON(http.StatusNotFound, api.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrConflict):
		return ctx.JSON(http.StatusConflict, api.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrForbidden):
		return ctx.JSON(http.StatusForbidden, api.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrInvalidInput):
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrTenantHasZones):
		return ctx.JSON(http.StatusConflict, api.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrVersionConflict):
		return ctx.JSON(http.StatusConflict, api.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrZoneNotActive):
		return ctx.JSON(http.StatusBadRequest, api.ErrorResponse{Error: err.Error()})
	default:
		slog.ErrorContext(ctx.Request().Context(), "request failed",
			"method", ctx.Request().Method, "path", ctx.Path(), "error", err)
		return ctx.JSON(http.StatusInternalServerError, api.ErrorResponse{Error: "internal server error"})
	}
}

func paginationDefaults(offset *int, limit *int) (int, int) {
	o, l := 0, 20
	if offset != nil {
		o = *offset
	}
	if limit != nil {
		l = *limit
	}
	if o < 0 {
		o = 0
	}
	if l <= 0 {
		l = 20
	}
	if l > 100 {
		l = 100
	}
	return o, l
}

func parseUUID(s string) uuid.UUID {
	u, _ := uuid.Parse(s)
	return u
}
