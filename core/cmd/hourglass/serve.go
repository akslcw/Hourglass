package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/akslcw/hourglass/internal/api"
	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/store"
	"github.com/akslcw/hourglass/internal/tracker"
)

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", defaultListenAddr, "HTTP listen address (e.g. :7468)")
	dataDir := fs.String("data", store.DefaultDataDir(), "data directory for SQLite database")
	password := fs.String("password", os.Getenv("HOURGLASS_PASSWORD"), "account sync password (or HOURGLASS_PASSWORD env)")
	agentKey := fs.String("agent-key", os.Getenv("HOURGLASS_AGENT_KEY"), "external AI agent API key (or HOURGLASS_AGENT_KEY env)")
	enableWeb := fs.Bool("web", false, "also expose web UI (default false: headless sync server)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "hourglass-cloud"
	}
	dev, err := st.EnsureSelfDevice(host, "linux_server")
	if err != nil {
		return fmt.Errorf("ensure server device: %w", err)
	}
	_ = st.SeedDefaultAnchors()

	tr, err := tracker.New(st, "linux_server")
	if err != nil {
		return fmt.Errorf("init tracker: %w", err)
	}
	defer tr.Close()
	tr.SetCollector("cloud", "running", "headless sync relay")

	asst := assistant.New(st, tr.OpenSpan)
	handler := api.New(st, tr, asst)
	handler.ConfigureCloud(*password)
	if *agentKey != "" {
		handler.ConfigureAgentKey(*agentKey)
	}
	if *enableWeb {
		handler.EnableCloudWeb()
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("hourglass cloud server listening",
			"addr", *addr,
			"data", *dataDir,
			"device", dev.Name,
			"passwordProtected", *password != "",
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		slog.Info("hourglass server shutting down")
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		return err
	}
}
