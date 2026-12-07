package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/caarlos0/env/v11"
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
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	var cfg config.APIConfig
	if err := env.Parse(&cfg); err != nil {
		slog.Error("failed to parse config", "error", err)
		os.Exit(1)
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
	txManager := postgres.NewTransactionManager(db)

	// DNS NOTIFY is disabled when no secondary is configured
	var zoneNotifier notifier.Notifier
	if secondaries := nonEmpty(cfg.Secondaries); len(secondaries) > 0 {
		zoneNotifier = dnsnotify.NewDNSNotifier(secondaries, logger)
	} else {
		slog.Warn("DNS_SECONDARY_SERVERS is empty, DNS NOTIFY disabled")
	}

	// Use cases
	tenantUC := usecase.NewTenantUseCase(tenantRepo)
	zoneUC := usecase.NewZoneUseCase(zoneRepo, zoneNotifier, logger)
	recordSetUC := usecase.NewRecordSetUseCase(recordSetRepo, zoneRepo, txManager, zoneNotifier, logger)

	// Admin tenants from the config file.
	// A missing file is an error only when API_CONFIG_FILE is set explicitly.
	configFile := cfg.ConfigFile
	if configFile == "" {
		configFile = config.DefaultAPIConfigFile
	}
	fileCfg, err := config.LoadAPIFile(configFile)
	switch {
	case err == nil:
		if err := tenantUC.EnsureAdmins(context.Background(), adminTenants(fileCfg)); err != nil {
			slog.Error("failed to register admin tenants", "error", err)
			os.Exit(1)
		}
		slog.Info("admin tenants registered", "path", configFile, "count", len(fileCfg.AdminTenants))
	case cfg.ConfigFile == "" && errors.Is(err, fs.ErrNotExist):
		slog.Warn("config file not found, no admin tenant is registered", "path", configFile)
	default:
		slog.Error("failed to load config file", "path", configFile, "error", err)
		os.Exit(1)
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

func adminTenants(cfg *config.APIFileConfig) []*domain.Tenant {
	tenants := make([]*domain.Tenant, len(cfg.AdminTenants))
	for i, t := range cfg.AdminTenants {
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
