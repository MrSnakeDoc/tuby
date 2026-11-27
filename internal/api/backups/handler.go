package backups

import (
	"fmt"
	"net/http"

	"github.com/MrSnakeDoc/tuby/internal/api/deps"
)

type handler struct{ backups deps.Backups }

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
