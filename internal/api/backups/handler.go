package backups

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/MrSnakeDoc/tuby/internal/api/deps"
	"github.com/MrSnakeDoc/tuby/internal/api/respond"
	"github.com/MrSnakeDoc/tuby/internal/backup"
	"github.com/MrSnakeDoc/tuby/internal/events"
)

type handler struct {
	backups deps.Backups
	updates *events.Hub
}

const maximumImportSize = 25 << 20

func (h *handler) export(writer http.ResponseWriter, request *http.Request) {
	if h.backups == nil {
		http.Error(writer, "backup export unavailable", http.StatusServiceUnavailable)
		return
	}
	result, err := h.backups.Export(request.Context())
	if err != nil {
		http.Error(writer, "export backup", http.StatusInternalServerError)
		return
	}
	filename := "tuby-backup-" + result.ExportedAt.Format("20060102T150405Z") + ".json"
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(result.Data)
}

func (h *handler) importBackup(writer http.ResponseWriter, request *http.Request) {
	if h.backups == nil {
		respond.Error(writer, http.StatusServiceUnavailable, "Backup import is unavailable.")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, maximumImportSize)
	data, err := io.ReadAll(request.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			respond.Error(writer, http.StatusRequestEntityTooLarge, "Backup file exceeds the 25 MiB limit.")
			return
		}
		respond.Error(writer, http.StatusBadRequest, "Could not read the backup file.")
		return
	}
	result, err := h.backups.Import(request.Context(), data)
	if err != nil {
		var validation *backup.ValidationError
		if errors.As(err, &validation) {
			respond.Error(writer, http.StatusBadRequest, validation.Message)
			return
		}
		respond.Error(writer, http.StatusInternalServerError, "Tuby could not restore this backup.")
		return
	}
	if h.updates != nil {
		h.updates.Publish(events.Update{Reason: "backup.imported", Scopes: events.AllScopes()})
	}
	respond.JSON(writer, http.StatusOK, result)
}
