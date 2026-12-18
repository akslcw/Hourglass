package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (srv *Server) handleExportJSON(w http.ResponseWriter, r *http.Request) {
	snap, err := srv.store.ExportSnapshot()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	dateTag := time.Now().Format("2006-01-02")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="hourglass-backup-%s.json"`, dateTag))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(snap)
}

func (srv *Server) handleExportSQLite(w http.ResponseWriter, r *http.Request) {
	tmpDir, err := os.MkdirTemp("", "hourglass-backup-*")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer os.RemoveAll(tmpDir)

	outPath := filepath.Join(tmpDir, "hourglass.db")
	if err := srv.store.BackupSQLite(outPath); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	f, err := os.Open(outPath)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()

	dateTag := time.Now().Format("2006-01-02")
	w.Header().Set("Content-Type", "application/x-sqlite3")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="hourglass-%s.db"`, dateTag))
	_, _ = io.Copy(w, f)
}
