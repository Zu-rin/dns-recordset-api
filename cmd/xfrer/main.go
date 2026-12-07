package main

import (
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Zu-rin/dns-recordset-api/internal/adapter/postgres"
	"github.com/Zu-rin/dns-recordset-api/internal/config"
	"github.com/Zu-rin/dns-recordset-api/internal/xfrer"
)

func main() {
	cfg, configFile, err := config.LoadXFRer()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	logger := cfg.Log.NewLogger()
	slog.SetDefault(logger)
	if configFile == "" {
		slog.Warn("config file not found, using defaults and environment variables", "path", config.DefaultXFRerConfigFile)
	} else {
		slog.Info("config file loaded", "path", configFile)
	}

	db, err := postgres.NewDB(cfg.Database)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	zoneRepo := postgres.NewZoneRepository(db)
	catalogRepo := postgres.NewCatalogRepository(db)

	srv := xfrer.NewXFRServer(zoneRepo, catalogRepo, &xfrer.Config{
		ListenAddr:     cfg.ListenAddr,
		AllowedClients: cfg.AllowedClients,
		CatalogZone:    cfg.CatalogZone,
	}, logger)
	slog.Info("serving catalog zone", "name", cfg.CatalogZone)

	go func() {
		if err := srv.ListenAndServe(); err != nil {
			slog.Error("XFRer server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down XFRer")
	if err := srv.Shutdown(); err != nil {
		slog.Error("XFRer shutdown error", "error", err)
	}
	slog.Info("XFRer stopped")
}
