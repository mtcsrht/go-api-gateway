package main

import (
	"context"
	"errors"
	"go-api-gateway/internal/config"
	"go-api-gateway/internal/discovery"
	"go-api-gateway/internal/docker"
	"go-api-gateway/internal/proxy"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("loading config", "err", err)
		os.Exit(1)
	}

	s := &http.Server{
		Addr:              cfg.Server.Addr,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
		MaxHeaderBytes:    cfg.Server.MaxHeaderBytes,
	}

	dockerClient, err := docker.NewDockerClient()
	if err != nil {
		slog.Error("Error creating docker client", "err", err.Error())
		os.Exit(1)
	}
	defer func() {
		if err := dockerClient.Close(); err != nil {
			slog.Error("closing docker client", "error", err)
			os.Exit(1)
		}
	}()

	containerService := docker.NewContainerService(dockerClient)

	go func() {

	}()
	backends, err := discovery.Backends(ctx, containerService, cfg.Labels)
	if err != nil {
		slog.Error("Error fetching containers", "err", err.Error())
	}

	s.Handler = proxy.NewHandler(backends)
	//TODO healthz and readyz

	errCh := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", s.Addr)
		if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		slog.Error("server failed", "err", err.Error())
		os.Exit(1)
	case <-ctx.Done():
	}

	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "err", err.Error())
		os.Exit(1)
	}
	slog.Info("graceful shutdown completed")
}
