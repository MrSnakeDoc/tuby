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
	"github.com/MrSnakeDoc/tuby/internal/events"
)

func TestExportDownloadsTimestampedJSON(t *testing.T) {
	exportedAt := time.Date(2026, time.November, 27, 8, 30, 0, 0, time.UTC)
	router := chi.NewRouter()
	Register(router, deps.Deps{Backups: &stubBackups{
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
	Register(router, deps.Deps{Backups: &stubBackups{err: errors.New("database unavailable")}})
	request := httptest.NewRequest(http.MethodGet, "/api/backup/export", http.NoBody)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError || response.Header().Get("Content-Disposition") != "" {
		t.Fatalf("status = %d, headers = %v", response.Code, response.Header())
	}
}

func TestImportReturnsValidatedSummary(t *testing.T) {
	backups := &stubBackups{importResult: backup.ImportResult{
		Categories: 2, Channels: 4, PreservedVideos: 3, SeenVideos: 7,
	}}
	updates := events.New("test-build")
	subscriber, unsubscribe := updates.Subscribe()
	defer unsubscribe()
	router := chi.NewRouter()
	Register(router, deps.Deps{Backups: backups, Updates: updates})
	request := httptest.NewRequest(http.MethodPost, "/api/backup/import", strings.NewReader(`{"version":1}`))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"channels":4`) ||
		string(backups.imported) != `{"version":1}` {
		t.Fatalf("status = %d, body = %q, imported = %q", response.Code, response.Body.String(), backups.imported)
	}
	select {
	case update := <-subscriber:
		if update.Reason != "backup.imported" || len(update.Scopes) != len(events.AllScopes()) {
			t.Fatalf("update = %#v", update)
		}
	default:
		t.Fatal("successful import did not publish an update")
	}
}

func TestImportReturnsValidationAndSizeErrors(t *testing.T) {
	validation := &backup.ValidationError{Message: "Backup contains duplicate channels."}
	for _, test := range []struct {
		name    string
		backups *stubBackups
		body    string
		status  int
		message string
	}{
		{
			name: "validation", backups: &stubBackups{err: validation}, body: `{}`, status: http.StatusBadRequest,
			message: validation.Message,
		},
		{
			name: "too large", backups: &stubBackups{}, body: strings.Repeat("x", maximumImportSize+1),
			status: http.StatusRequestEntityTooLarge, message: "25 MiB",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			updates := events.New("test-build")
			subscriber, unsubscribe := updates.Subscribe()
			defer unsubscribe()
			router := chi.NewRouter()
			Register(router, deps.Deps{Backups: test.backups, Updates: updates})
			request := httptest.NewRequest(http.MethodPost, "/api/backup/import", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != test.status || !strings.Contains(response.Body.String(), test.message) {
				t.Fatalf("status = %d, body = %q", response.Code, response.Body.String())
			}
			select {
			case update := <-subscriber:
				t.Fatalf("failed import published update %#v", update)
			default:
			}
		})
	}
}

type stubBackups struct {
	result       backup.Export
	importResult backup.ImportResult
	imported     []byte
	err          error
}

func (s *stubBackups) Export(context.Context) (backup.Export, error) {
	return s.result, s.err
}

func (s *stubBackups) Import(_ context.Context, data []byte) (backup.ImportResult, error) {
	s.imported = append([]byte(nil), data...)
	return s.importResult, s.err
}
