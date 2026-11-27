package backup

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/MrSnakeDoc/tuby/internal/store"
)

func TestImportValidatesAndMapsV1Document(t *testing.T) {
	now := mustTime(t, "2026-11-27T09:00:00Z")
	document := validImportDocument(t)
	database := &stubImportStore{}
	service := New(database)
	service.now = func() time.Time { return now }
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	result, err := service.Import(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	if result.Categories != 1 || result.Channels != 1 ||
		result.PreservedVideos != 1 || result.SeenVideos != 1 {
		t.Fatalf("import result = %#v", result)
	}
	if len(database.restore.Categories) != 1 || len(database.restore.Categories[0].Channels) != 1 ||
		len(database.restore.PreservedVideos) != 1 || len(database.restore.Reconciliations) != 1 ||
		!database.restore.RestoredAt.Equal(now) {
		t.Fatalf("restore = %#v", database.restore)
	}
}

func TestImportRejectsMalformedAndUnsupportedDocuments(t *testing.T) {
	service := New(&stubImportStore{})
	service.now = func() time.Time { return mustTime(t, "2026-11-27T09:00:00Z") }
	tests := []struct {
		name string
		data []byte
	}{
		{name: "empty", data: nil},
		{name: "trailing document", data: []byte(`{"format":"tuby-backup","version":1} {}`)},
		{name: "wrong format", data: []byte(`{"format":"something-else","version":1}`)},
		{name: "future version", data: []byte(`{"format":"tuby-backup","version":2}`)},
		{name: "unknown field", data: append(validImportJSON(t), []byte{}...)},
	}
	var document map[string]any
	if err := json.Unmarshal(tests[len(tests)-1].data, &document); err != nil {
		t.Fatal(err)
	}
	document["unknown"] = true
	tests[len(tests)-1].data, _ = json.Marshal(document)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.Import(context.Background(), test.data)
			if !errors.Is(err, ErrInvalidBackup) {
				t.Fatalf("error = %v, want invalid backup", err)
			}
		})
	}
}

func TestImportRejectsCrossFieldInvariantViolations(t *testing.T) {
	now := mustTime(t, "2026-11-27T09:00:00Z")
	tests := []struct {
		name   string
		mutate func(*DocumentV1)
	}{
		{name: "missing default", mutate: func(value *DocumentV1) { value.Categories[0].Default = false }},
		{name: "disabled content", mutate: func(value *DocumentV1) {
			value.Categories[0].Channels[0].IncludeLong = false
		}},
		{name: "preserved without state", mutate: func(value *DocumentV1) {
			value.PreservedVideos[0].Unseen = false
		}},
		{name: "seen is preserved", mutate: func(value *DocumentV1) {
			value.Reconciliation[0].SeenVideos[0].YouTubeID = value.PreservedVideos[0].YouTubeID
		}},
		{name: "future cutoff", mutate: func(value *DocumentV1) {
			value.Reconciliation[0].NotificationCutoff = now.Add(6 * time.Minute)
		}},
		{name: "missing reconciliation", mutate: func(value *DocumentV1) { value.Reconciliation = nil }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document := validImportDocument(t)
			test.mutate(&document)
			data, err := json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			service := New(&stubImportStore{})
			service.now = func() time.Time { return now }
			if _, err := service.Import(context.Background(), data); !errors.Is(err, ErrInvalidBackup) {
				t.Fatalf("error = %v, want invalid backup", err)
			}
		})
	}
}

func validImportJSON(t *testing.T) []byte {
	t.Helper()
	data, err := json.Marshal(validImportDocument(t))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func validImportDocument(t *testing.T) DocumentV1 {
	t.Helper()
	exportedAt := mustTime(t, "2026-11-27T08:30:00Z")
	channelID := "UCHnyfMqiRRG1u-2MsSQLbXA"
	duration := int64(742)
	return DocumentV1{
		Format: Format, Version: CurrentVersion, ExportedAt: exportedAt,
		Categories: []CategoryV1{{
			Name: "Uncategorized", Default: true,
			Channels: []ChannelV1{{
				YouTubeID: channelID, SourceURL: "https://www.youtube.com/@veritasium",
				Title: "Veritasium", IncludeLong: true, NotificationLevel: "off",
			}},
		}},
		PreservedVideos: []PreservedVideoV1{{
			YouTubeID: "video-missed", ChannelYouTubeID: channelID, Title: "Missed",
			URL:         "https://www.youtube.com/watch?v=video-missed",
			PublishedAt: exportedAt.Add(-time.Hour), DiscoveredAt: exportedAt.Add(-time.Hour),
			LastSeenAt: exportedAt, Unseen: true, DurationSeconds: &duration,
		}},
		Reconciliation: []ReconciliationV1{{
			ChannelYouTubeID: channelID, NotificationCutoff: exportedAt,
			SeenVideos: []SeenVideoV1{{YouTubeID: "video-seen", WatchedAt: exportedAt.Add(-time.Minute)}},
		}},
	}
}

type stubImportStore struct {
	restore store.BackupRestore
	err     error
}

func (s *stubImportStore) BackupSnapshot(context.Context, time.Time) (store.BackupSnapshot, error) {
	return store.BackupSnapshot{}, nil
}

func (s *stubImportStore) RestoreBackup(_ context.Context, restore store.BackupRestore) error {
	s.restore = restore
	return s.err
}
