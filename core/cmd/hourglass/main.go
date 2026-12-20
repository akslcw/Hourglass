package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/akslcw/hourglass/internal/api"
	"github.com/akslcw/hourglass/internal/assistant"
	"github.com/akslcw/hourglass/internal/collector/hyprland"
	"github.com/akslcw/hourglass/internal/collector/wlidle"
	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
	hgsync "github.com/akslcw/hourglass/internal/sync"
	"github.com/akslcw/hourglass/internal/tracker"
)

const (
	defaultAddr       = "127.0.0.1:7468"
	defaultListenAddr = ":7468"
)

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "hourglass: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return cmdRun(args)
	}
	switch args[0] {
	case "run":
		return cmdRun(args[1:])
	case "serve":
		return cmdServe(args[1:])
	case "pause":
		return cmdPause(args[1:])
	case "resume":
		return cmdResume(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "device":
		return cmdDevice(args[1:])
	case "notify-digest":
		return cmdNotifyDigest(args[1:])
	case "version", "-v", "--version":
		fmt.Printf("hourglass %s\n", model.Version)
		return nil
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

func printUsage() {
	fmt.Println(`Hourglass — personal time & rhythm engine

Usage:
  hourglass [run] [--addr 127.0.0.1:7468] [--data <dir>]
  hourglass serve [--addr :7468] [--data <dir>] [--password <pass>]
  hourglass pause [minutes] [--addr 127.0.0.1:7468]
  hourglass resume [--addr 127.0.0.1:7468]
  hourglass status [--addr 127.0.0.1:7468] [--json]
  hourglass notify-digest [--addr 127.0.0.1:7468]
  hourglass device add <name> [--data <dir>] [--platform <platform>]
  hourglass version`)
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	addr := fs.String("addr", defaultListenAddr, "HTTP listen address")
	dataDir := fs.String("data", store.DefaultDataDir(), "data directory for SQLite database")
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
		host = "hourglass-host"
	}
	platform := hyprland.Platform()
	dev, err := st.EnsureSelfDevice(host, platform)
	if err != nil {
		return fmt.Errorf("ensure self device: %w", err)
	}

	tr, err := tracker.New(st, platform)
	if err != nil {
		return fmt.Errorf("init tracker: %w", err)
	}
	defer tr.Close()

	asst := assistant.New(st, tr.OpenSpan)
	handler := api.New(st, tr, asst)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	syncClient := hgsync.NewClient(st)
	handler.SetSyncTrigger(func() (int, int, error) {
		return syncClient.SyncOnce(context.Background())
	})
	go syncClient.Run(ctx)

	// Start periodic 60s checkpoint loop
	go tr.RunCheckpoints(ctx)

	// Start Hyprland (or stub) window collector
	go hyprland.Run(ctx,
		func(app, title string, at time.Time) {
			tr.Observe(tracker.Observation{App: app, Title: title, At: at})
		},
		func(name, state, detail string) {
			tr.SetCollector(name, state, detail)
		},
	)

	// Start Wayland ext-idle-notify-v1 collector (5m default timeout)
	go wlidle.Run(ctx, wlidle.DefaultTimeout, func(idle bool, at time.Time) {
		if idle {
			tr.SetPresence(tracker.PresenceIdle, at)
		} else {
			tr.SetPresence(tracker.PresenceActive, at)
		}
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("hourglass listening",
			"addr", *addr,
			"data", *dataDir,
			"device", dev.Name,
			"platform", platform,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		slog.Info("hourglass shutting down")
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	case err := <-errCh:
		return err
	}
}

func cmdPause(args []string) error {
	// Support both `hourglass pause 30 --addr ...` and `hourglass pause --addr ... 30`.
	addr := defaultAddr
	minutes := 0
	var positional []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--addr" && i+1 < len(args) {
			addr = args[i+1]
			i++
		} else if strings.HasPrefix(args[i], "--addr=") {
			addr = strings.TrimPrefix(args[i], "--addr=")
		} else {
			positional = append(positional, args[i])
		}
	}
	if len(positional) > 0 {
		n, err := strconv.Atoi(positional[0])
		if err != nil || n < 0 {
			return fmt.Errorf("invalid minutes %q", positional[0])
		}
		minutes = n
	}

	body, _ := json.Marshal(map[string]int{"minutes": minutes})
	resp, err := daemonRequest(http.MethodPost, addr, "/api/pause", body)
	if err != nil {
		return err
	}
	if minutes == 0 {
		fmt.Println("Paused until manual resume.")
	} else {
		fmt.Printf("Paused for %d minutes.\n", minutes)
	}
	_ = resp
	return nil
}

func cmdResume(args []string) error {
	fs := flag.NewFlagSet("resume", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr, "daemon HTTP address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if _, err := daemonRequest(http.MethodPost, *addr, "/api/resume", nil); err != nil {
		return err
	}
	fmt.Println("Tracking resumed.")
	return nil
}

func cmdStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	addr := fs.String("addr", defaultAddr, "daemon HTTP address")
	asJSON := fs.Bool("json", false, "output raw JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	raw, err := daemonRequest(http.MethodGet, *addr, "/api/status", nil)
	if err != nil {
		return err
	}
	if *asJSON {
		fmt.Println(string(raw))
		return nil
	}
	var st struct {
		Version     string `json:"version"`
		Device      model.Device `json:"device"`
		Collector   tracker.CollectorInfo `json:"collector"`
		Presence    string `json:"presence"`
		PausedUntil *int64 `json:"pausedUntil"`
		Current     *tracker.CurrentSnapshot `json:"current"`
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return err
	}
	fmt.Printf("Hourglass %s (%s / %s)\n", st.Version, st.Device.Name, st.Device.Platform)
	fmt.Printf("Collector: %s [%s]", st.Collector.Name, st.Collector.State)
	if st.Collector.Detail != "" {
		fmt.Printf(" (%s)", st.Collector.Detail)
	}
	fmt.Println()
	fmt.Printf("Presence:  %s\n", st.Presence)
	if st.PausedUntil != nil {
		if *st.PausedUntil == -1 {
			fmt.Println("Paused:    until manual resume")
		} else {
			fmt.Printf("Paused:    until %s\n", time.UnixMilli(*st.PausedUntil).In(time.Local).Format("15:04:05"))
		}
	}
	if st.Current != nil {
		fmt.Printf("Current:   %s [%s] (%s)\n", st.Current.Label, st.Current.Category, st.Current.App)
	} else {
		fmt.Println("Current:   (none)")
	}
	return nil
}

func cmdDevice(args []string) error {
	if len(args) == 0 || args[0] != "add" {
		return errors.New("usage: hourglass device add <name> [--data <dir>] [--platform <platform>]")
	}
	fs := flag.NewFlagSet("device add", flag.ContinueOnError)
	dataDir := fs.String("data", store.DefaultDataDir(), "data directory")
	platform := fs.String("platform", "", "optional device platform (e.g. android_phone, windows)")

	// Allow `<name>` before or after flags.
	var flagArgs, posArgs []string
	rest := args[1:]
	for i := 0; i < len(rest); i++ {
		if strings.HasPrefix(rest[i], "-") {
			flagArgs = append(flagArgs, rest[i])
			if !strings.Contains(rest[i], "=") && i+1 < len(rest) {
				flagArgs = append(flagArgs, rest[i+1])
				i++
			}
		} else {
			posArgs = append(posArgs, rest[i])
		}
	}
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}
	if len(posArgs) == 0 || strings.TrimSpace(posArgs[0]) == "" {
		return errors.New("device name is required: hourglass device add <name>")
	}
	name := strings.TrimSpace(posArgs[0])

	st, err := store.Open(*dataDir)
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	rawTok, hash, err := hgsync.GenerateToken()
	if err != nil {
		return err
	}
	dev, err := st.AddDevice(name, *platform, hash)
	if err != nil {
		return err
	}
	fmt.Printf("Added sync device %q (id: %s)\n", dev.Name, dev.ID)
	fmt.Printf("Sync token (shown once — save it now):\n%s\n", rawTok)
	return nil
}

func daemonRequest(method, addr, path string, body []byte) ([]byte, error) {
	base := addr
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") {
		base = "http://" + base
	}
	var rdr io.Reader
	if len(body) > 0 {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, strings.TrimRight(base, "/")+path, rdr)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("connect to daemon at %s: %w", addr, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("daemon returned %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}
