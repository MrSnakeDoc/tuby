package backups

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/MrSnakeDoc/tuby/internal/api/deps"
	"github.com/MrSnakeDoc/tuby/internal/backup"
)

func TestExportDownloadsTimestampedJSON(t *testing.T) {
	exportedAt := time.Date(2026, time.November, 27, 8, 30, 0, 0, time.UTC)
	router := chi.NewRouter()
	Register(router, deps.Deps{Backups: stubBackups{
		result: backup.Export{Data: []byte("{\n  \"version\": 1\n}\n"), ExportedAt: exportedAt},
	}})
	request := httptest.NewRequest(http.MethodGet, "/api/backup/export", http.NoBody)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if response.Header().Get("Content-Disposition") !=
		`attachment; filename="tuby-backup-20261127T083000Z.json"` {
		t.Fatalf("Content-Disposition = %q", response.Header().Get("Content-Disposition"))
	}
	if !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") ||
		response.Header().Get("Cache-Control") != "no-store" || response.Body.String() == "" {
		t.Fatalf("headers = %v, body = %q", response.Header(), response.Body.String())
	}
}

func TestExportFailureDoesNotReturnPartialDownload(t *testing.T) {
	router := chi.NewRouter()
	Register(router, deps.Deps{Backups: stubBackups{err: errors.New("database unavailable")}})
	request := httptest.NewRequest(http.MethodGet, "/api/backup/export", http.NoBody)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || response.Header().Get("Content-Disposition") != "" {
		t.Fatalf("status = %d, headers = %v", response.Code, response.Header())
	}
}

type stubBackups struct {
	result backup.Export
	err    error
}

func (s stubBackups) Export(context.Context) (backup.Export, error) {
	return s.result, s.err
}
