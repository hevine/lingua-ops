// Command lingua-ops runs the service console: registry API, telemetry loop,
// process supervisor and the embedded web UI in a single binary.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pcxx/lingua-ops/internal/api"
	"github.com/pcxx/lingua-ops/internal/collector"
	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/core"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/httpx"
	"github.com/pcxx/lingua-ops/internal/pool"
	"github.com/pcxx/lingua-ops/internal/sse"
	"github.com/pcxx/lingua-ops/internal/store"
	"github.com/pcxx/lingua-ops/internal/supervisor"
	"github.com/pcxx/lingua-ops/internal/webui"
)

var version = "0.1.0"

func main() {
	if err := run(); err != nil {
		slog.Error("startup failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	logger := newLogger(cfg.Env)
	slog.SetDefault(logger)

	st, err := store.New(cfg)
	if err != nil {
		return err
	}
	defer st.Close()

	if removed := st.PruneLogs(cfg.LogRetentionDays); removed > 0 {
		logger.Info("log retention applied", "removed", removed, "days", cfg.LogRetentionDays)
	}

	hub := sse.NewHub()

	var col *collector.Collector
	sup := supervisor.New(st, supervisor.Sink{
		OnLog: func(svcID, line string) {
			hub.Broadcast(sse.Message{Type: "log", Data: map[string]any{
				"serviceId": svcID, "line": line, "at": time.Now(),
			}})
		},
		OnExit: func(svc domain.Service, pid int, err error, deliberate bool) {
			if deliberate {
				// We sent the signal ourselves. core.Stop already recorded an
				// "已停止" event, and a deliberate SIGTERM is neither a crash nor
				// a restart-loop restart, so do not report or count it.
				return
			}
			if col != nil {
				col.NoteExit(svc.ID, err == nil)
			}
			sev := domain.SeverityCritical
			msg := fmt.Sprintf("%s 进程退出 pid=%d", svc.Name, pid)
			if err == nil {
				sev = domain.SeverityInfo
				msg = fmt.Sprintf("%s 进程正常结束 pid=%d", svc.Name, pid)
			} else {
				msg = fmt.Sprintf("%s 进程异常退出 pid=%d: %v", svc.Name, pid, err)
			}
			evt := domain.Event{
				ID: fmt.Sprintf("evt-%d-%s", time.Now().UnixNano(), svc.ID), ServiceID: svc.ID,
				ServiceName: svc.Name, Type: "service.exit", Severity: sev, Message: msg, At: time.Now(),
			}
			st.AppendEvent(evt)
			hub.Broadcast(sse.Message{Type: "event", Data: evt})
		},
	})

	col = collector.New(st, hub, sup, cfg)
	mgr := core.New(st, col, sup, hub, cfg)

	// Model pool: data authority + scheduler for the shared line/pack pool.
	poolMod, err := pool.New(cfg)
	if err != nil {
		return err
	}
	poolAPI := pool.NewAPI(poolMod, cfg.APIToken, logger)
	poolAPI.SetEventSink(func(eventType, severity, message string) {
		evt := domain.Event{
			ID: fmt.Sprintf("evt-%d-pool", time.Now().UnixNano()),
			Type: eventType, Severity: severity,
			Message: message, At: time.Now(),
		}
		st.AppendEvent(evt)
		hub.Broadcast(sse.Message{Type: "event", Data: evt})
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go col.Run(ctx)

	router := api.New(mgr, hub, cfg, st).Routes()
	handler := httpx.Chain(router,
		httpx.WithRecovery(logger),
		httpx.WithRequestID,
		httpx.WithLogging(logger),
		httpx.WithSecurityHeaders,
		httpx.WithCORS(cfg.CORSOrigins),
		httpx.WithAuth(cfg.APIToken),
		httpx.WithRateLimit(60, 120),
	)
	poolHandler := httpx.Chain(poolAPI,
		httpx.WithRecovery(logger),
		httpx.WithRequestID,
		httpx.WithLogging(logger),
		httpx.WithSecurityHeaders,
		httpx.WithCORS(cfg.CORSOrigins),
	)

	mux := http.NewServeMux()
	mux.Handle("/api/pool/", poolHandler)
	mux.Handle("/api/", handler)
	mux.Handle("/", webui.Handler())

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	// Managed services with autoStart are launched after the API is reachable so
	// a failing service never prevents the console from booting.
	go autostart(st, sup, logger)

	logger.Info("console listening",
		"addr", cfg.Addr, "env", cfg.Env, "data", cfg.DataDir,
		"registry", cfg.RegistryPath, "interval", cfg.MetricsInterval.String(), "version", version)

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case sig := <-sigCh:
		logger.Info("shutdown signal received", "signal", sig.String())
	case err := <-errCh:
		logger.Error("server error", "err", err)
	}

	cancel()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), cfg.ShutdownGrace)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("http shutdown incomplete", "err", err)
	}
	sup.Shutdown(5 * time.Second)
	logger.Info("console stopped")
	return nil
}

func autostart(st *store.Store, sup *supervisor.Manager, logger *slog.Logger) {
	time.Sleep(1500 * time.Millisecond)
	for _, svc := range st.ListServices() {
		if svc.Mode == domain.ModeManaged && svc.AutoStart {
			if _, err := sup.Start(svc); err != nil {
				logger.Warn("autostart failed", "service", svc.ID, "err", err)
				continue
			}
			logger.Info("autostarted", "service", svc.ID)
		}
	}
}

func newLogger(env string) *slog.Logger {
	level := slog.LevelInfo
	if env == "dev" {
		level = slog.LevelDebug
	}
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == "time" {
				a.Value = slog.StringValue(a.Value.Time().Format(time.RFC3339))
			}
			return a
		},
	})
	return slog.New(h)
}
