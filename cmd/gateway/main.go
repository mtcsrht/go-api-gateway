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

	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"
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

	router := &proxy.Router{}
	refresh := func() error {
		backends, err := discovery.Backends(ctx, containerService, cfg.Labels)
		if err != nil {
			if ctx.Err() != nil {
				return err
			}
			return err
		}
		router.Update(backends)
		slog.Info("routes updated", "count", len(backends))
		return nil
	}

	if err := refresh(); err != nil {
		slog.Error("Error refreshing backends", "err", err.Error())
		os.Exit(1)
	}

	mux := http.NewServeMux()
	// Liveness: the process is up and serving.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	// Readiness: the docker daemon is reachable, so routes can follow container changes.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if _, err := dockerClient.Ping(pingCtx, client.PingOptions{}); err != nil {
			http.Error(w, "docker unreachable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle("/", router)
	s.Handler = mux

	go func() {
		f := make(client.Filters).
			Add("type", string(events.ContainerEventType)).
			Add("label", cfg.Labels.Enable+"=true").
			Add("event", string(events.ActionStart), string(events.ActionDie))
		for {
			res := dockerClient.Events(ctx, client.EventsListOptions{Filters: f})
		inner:
			for {
				select {
				case <-res.Messages:
					refresh()
				case err := <-res.Err:
					if ctx.Err() != nil {
						return
					}
					slog.Error("docker events", "err", err)
					break inner
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				refresh()
			}
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		var err error
		if cfg.Server.TLSCert != "" {
			slog.Info("listening", "addr", s.Addr, "tls", true)
			err = s.ListenAndServeTLS(cfg.Server.TLSCert, cfg.Server.TLSKey)
		} else {
			slog.Info("listening", "addr", s.Addr, "tls", false)
			err = s.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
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
