package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"

	"github.com/Zu-rin/dns-recordset-api/internal/adapter/dnsnotify"
	"github.com/Zu-rin/dns-recordset-api/internal/adapter/postgres"
	"github.com/Zu-rin/dns-recordset-api/internal/api"
	"github.com/Zu-rin/dns-recordset-api/internal/config"
	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/handler"
	"github.com/Zu-rin/dns-recordset-api/internal/handler/middleware"
	"github.com/Zu-rin/dns-recordset-api/internal/port/notifier"
	"github.com/Zu-rin/dns-recordset-api/internal/usecase"
)

func main() {
	cfg, configFile, err := config.LoadAPI()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	logger := cfg.Log.NewLogger()
	slog.SetDefault(logger)
	if configFile == "" {
		slog.Warn("config file not found, using defaults and environment variables", "path", config.DefaultAPIConfigFile)
	} else {
		slog.Info("config file loaded", "path", configFile)
	}

	// Database
	db, err := postgres.NewDB(cfg.Database)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	// Repositories
	tenantRepo := postgres.NewTenantRepository(db)
	zoneRepo := postgres.NewZoneRepository(db)
	recordSetRepo := postgres.NewRecordSetRepository(db)
	catalogRepo := postgres.NewCatalogRepository(db)
	txManager := postgres.NewTransactionManager(db)

	// DNS NOTIFY is disabled when no secondary is configured
	var zoneNotifier notifier.Notifier
	if secondaries := nonEmpty(cfg.DNS.SecondaryServers); len(secondaries) > 0 {
		zoneNotifier = dnsnotify.NewDNSNotifier(secondaries, logger)
	} else {
		slog.Warn("dns.secondary_servers is empty, DNS NOTIFY disabled")
	}

	// Use cases
	tenantUC := usecase.NewTenantUseCase(tenantRepo, zoneRepo, txManager)
	zoneUC := usecase.NewZoneUseCase(tenantRepo, zoneRepo, catalogRepo, txManager, zoneNotifier, cfg.DNS.CatalogZone, logger)
	recordSetUC := usecase.NewRecordSetUseCase(recordSetRepo, zoneRepo, txManager, zoneNotifier, logger)

	if err := tenantUC.EnsureAdmins(context.Background(), adminTenants(cfg.AdminTenants)); err != nil {
		slog.Error("failed to register admin tenants", "error", err)
		os.Exit(1)
	}
	if len(cfg.AdminTenants) == 0 {
		slog.Warn("no admin tenant is configured")
	} else {
		slog.Info("admin tenants registered", "count", len(cfg.AdminTenants))
	}

	// Handler
	server := handler.NewServer(tenantUC, zoneUC, recordSetUC)

	// Echo
	e := echo.New()
	e.HideBanner = true
	e.Use(echoMiddleware.RequestID())
	e.Use(echoMiddleware.Recover())
	e.Use(echoMiddleware.RequestLogger())

	// Health checks
	e.GET("/healthz", func(c echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	e.GET("/readyz", func(c echo.Context) error {
		if err := db.PingContext(c.Request().Context()); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "not ready"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
	})

	// Admin middleware for admin routes
	adminMW := middleware.AdminOnlyMiddleware(tenantRepo)
	adminOps := map[string][]echo.MiddlewareFunc{
		"listTenants":  {adminMW},
		"createTenant": {adminMW},
		"getTenant":    {adminMW},
		"updateTenant": {adminMW},
		"deleteTenant": {adminMW},
		"listAllZones": {adminMW},
	}

	api.RegisterHandlersWithOptions(e, server, api.RegisterHandlersOptions{
		BaseURL:              "/v1",
		OperationMiddlewares: adminOps,
	})

	// Graceful shutdown
	go func() {
		if err := e.Start(cfg.HTTPAddr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down server")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		slog.Error("server forced shutdown", "error", err)
	}
	slog.Info("server stopped")
}

func adminTenants(configured []config.AdminTenantConfig) []*domain.Tenant {
	tenants := make([]*domain.Tenant, len(configured))
	for i, t := range configured {
		tenants[i] = &domain.Tenant{ID: domain.TenantID(t.ID), Name: t.Name, Description: t.Description, IsAdmin: true}
	}
	return tenants
}

func nonEmpty(values []string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
