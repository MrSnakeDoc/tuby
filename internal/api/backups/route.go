package backups

import (
	"github.com/go-chi/chi/v5"

	"github.com/MrSnakeDoc/tuby/internal/api/deps"
)

func Register(router chi.Router, dependencies deps.Deps) {
	handler := &handler{backups: dependencies.Backups, updates: dependencies.Updates}
	router.Get("/api/backup/export", handler.export)
	router.Post("/api/backup/import", handler.importBackup)
}
