package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

type androidReleaseMeta struct {
	VersionCode int    `json:"versionCode"`
	VersionName string `json:"versionName"`
	Notes       string `json:"notes"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	UpdatedAt   int64  `json:"updatedAt"`
}

func (srv *Server) androidReleasesDir() string {
	return filepath.Join(srv.store.DataDir(), "releases")
}

// handleAndroidLatest returns metadata about the latest Android APK hosted in <dataDir>/releases/.
func (srv *Server) handleAndroidLatest(w http.ResponseWriter, r *http.Request) {
	if _, ok := srv.requireSyncBearer(w, r); !ok {
		return
	}
	dir := srv.androidReleasesDir()
	metaPath := filepath.Join(dir, "android.json")
	apkPath := filepath.Join(dir, "hourglass-android.apk")

	raw, err := os.ReadFile(metaPath)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	stat, err := os.Stat(apkPath)
	if err != nil || stat.Size() == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	var meta androidReleaseMeta
	if err := json.Unmarshal(raw, &meta); err != nil || meta.VersionCode <= 0 {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	if meta.Size <= 0 {
		meta.Size = stat.Size()
	}
	if meta.SHA256 == "" {
		if f, err := os.Open(apkPath); err == nil {
			h := sha256.New()
			_, _ = io.Copy(h, f)
			f.Close()
			meta.SHA256 = hex.EncodeToString(h.Sum(nil))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available":   true,
		"versionCode": meta.VersionCode,
		"versionName": meta.VersionName,
		"notes":       meta.Notes,
		"sha256":      meta.SHA256,
		"size":        meta.Size,
		"updatedAt":   meta.UpdatedAt,
		"downloadUrl": "/sync/v1/android/apk",
	})
}

// handleAndroidAPK streams the signed release APK to authenticated paired Android devices.
func (srv *Server) handleAndroidAPK(w http.ResponseWriter, r *http.Request) {
	if _, ok := srv.requireSyncBearer(w, r); !ok {
		return
	}
	apkPath := filepath.Join(srv.androidReleasesDir(), "hourglass-android.apk")
	f, err := os.Open(apkPath)
	if err != nil {
		writeErr(w, http.StatusNotFound, "release apk not found on server")
		return
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", `attachment; filename="hourglass-android.apk"`)
	w.Header().Set("Content-Length", strconv.FormatInt(stat.Size(), 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}
