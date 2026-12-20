package sync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/akslcw/hourglass/internal/model"
	"github.com/akslcw/hourglass/internal/store"
)

const (
	SettingRemoteURL        = "remote_sync_url"
	SettingRemoteToken      = "remote_sync_token"
	SettingRemotePushCursor = "remote_push_cursor"
	SettingRemotePullCursor = "remote_pull_cursor"
	SettingRemoteLastSyncAt = "remote_last_sync_at"
	SettingRemoteLastError  = "remote_last_error"

	remoteOriginTag = "__remote_cloud__"
)

// Client periodically pushes local changes to a personal Hourglass cloud server
// and pulls changes from other devices (phone/tablet/web) back into the local SQLite store.
type Client struct {
	store *store.Store
	http  *http.Client
	mu    sync.Mutex
}

// NewClient constructs a background cloud sync client backed by s.
func NewClient(s *store.Store) *Client {
	return &Client{
		store: s,
		http:  &http.Client{Timeout: 12 * time.Second},
	}
}

// Run executes SyncOnce shortly after startup and every 60s until ctx is cancelled.
func (c *Client) Run(ctx context.Context) {
	// Small initial delay so collectors settle first.
	select {
	case <-ctx.Done():
		return
	case <-time.After(5 * time.Second):
	}
	if _, _, err := c.SyncOnce(ctx); err != nil {
		slog.Debug("cloud sync initial tick", "err", err)
	}

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, _, err := c.SyncOnce(ctx); err != nil {
				slog.Debug("cloud sync tick", "err", err)
			}
		}
	}
}

func (c *Client) getCursor(key string) int64 {
	v, ok := c.store.GetSetting(key)
	if !ok {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if n < 0 {
		return 0
	}
	return n
}

// SyncOnce performs one push + pull round-trip against the configured remote server.
func (c *Client) SyncOnce(ctx context.Context) (pushed, pulled int, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	rawURL, okU := c.store.GetSetting(SettingRemoteURL)
	rawTok, okT := c.store.GetSetting(SettingRemoteToken)
	baseURL := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	token := strings.TrimSpace(rawTok)
	if !okU || !okT || baseURL == "" || token == "" {
		return 0, 0, nil
	}

	recordErr := func(e error) (int, int, error) {
		_ = c.store.SetSetting(SettingRemoteLastError, e.Error())
		return pushed, pulled, e
	}

	// 1. Push local changes in batches (skipping rows that originated from remote pull).
	// Always send local device metadata on the first batch so the server knows device names.
	localDevices := c.store.ListDeviceMetas()
	pushCursor := c.getCursor(SettingRemotePushCursor)
	sentDevices := false
	for batch := 0; batch < 100; batch++ {
		changes, nextCursor, more, err := c.store.PullSyncChanges(remoteOriginTag, pushCursor, 200)
		if err != nil {
			return recordErr(fmt.Errorf("read local changes: %w", err))
		}
		if len(changes) > 0 || (!sentDevices && len(localDevices) > 0) {
			var devsToSend []model.Device
			if !sentDevices {
				devsToSend = localDevices
				sentDevices = true
			}
			acc, err := c.pushBatch(ctx, baseURL, token, changes, devsToSend)
			if err != nil {
				return recordErr(err)
			}
			pushed += acc
		}
		if nextCursor > pushCursor {
			pushCursor = nextCursor
			_ = c.store.SetSetting(SettingRemotePushCursor, strconv.FormatInt(pushCursor, 10))
		}
		if !more {
			break
		}
	}

	// 2. Pull remote changes from phone/tablet/server Web UI.
	pullCursor := c.getCursor(SettingRemotePullCursor)
	for batch := 0; batch < 100; batch++ {
		changes, remoteDevices, nextCursor, more, err := c.pullBatch(ctx, baseURL, token, pullCursor)
		if err != nil {
			return recordErr(err)
		}
		for _, d := range remoteDevices {
			_ = c.store.UpsertDeviceMeta(d.ID, d.Name, d.Platform)
		}
		for _, ch := range changes {
			applied, err := c.store.ApplySyncChange(remoteOriginTag, ch)
			if err != nil {
				slog.Warn("cloud sync apply skipped row", "table", ch.Table, "err", err)
				continue
			}
			if applied {
				pulled++
			}
		}
		if nextCursor > pullCursor {
			pullCursor = nextCursor
			_ = c.store.SetSetting(SettingRemotePullCursor, strconv.FormatInt(pullCursor, 10))
		}
		if !more {
			break
		}
	}

	_ = c.store.SetSetting(SettingRemoteLastSyncAt, strconv.FormatInt(time.Now().UnixMilli(), 10))
	_ = c.store.SetSetting(SettingRemoteLastError, "")
	return pushed, pulled, nil
}

func (c *Client) pushBatch(ctx context.Context, baseURL, token string, changes []store.SyncChange, devices []model.Device) (int, error) {
	bodyMap := map[string]any{"changes": changes}
	if len(devices) > 0 {
		bodyMap["devices"] = devices
	}
	payload, err := json.Marshal(bodyMap)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/sync/v1/push", bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("push failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("push HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		Accepted int `json:"accepted"`
	}
	_ = json.Unmarshal(body, &out)
	return out.Accepted, nil
}

func (c *Client) pullBatch(ctx context.Context, baseURL, token string, since int64) ([]store.SyncChange, []model.Device, int64, bool, error) {
	u := fmt.Sprintf("%s/sync/v1/pull?since=%d&limit=500", baseURL, since)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, since, false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, since, false, fmt.Errorf("pull failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, since, false, fmt.Errorf("pull HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		Changes []store.SyncChange `json:"changes"`
		Devices []model.Device     `json:"devices"`
		Cursor  int64              `json:"cursor"`
		More    bool               `json:"more"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		return nil, nil, since, false, fmt.Errorf("decode pull response: %w", err)
	}
	return out.Changes, out.Devices, out.Cursor, out.More, nil
}
