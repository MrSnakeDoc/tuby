package backup

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/MrSnakeDoc/tuby/internal/store"
)

func TestExportMapsSnapshotToIndentedV1Document(t *testing.T) {
	exportedAt := mustTime(t, "2026-11-27T08:30:00Z")
	notificationEnabled := exportedAt.Add(-time.Hour)
	database := &stubSnapshotStore{snapshot: store.BackupSnapshot{
		Categories: []store.BackupCategory{{
			Category: store.Category{Name: "Tech"},
			Channels: []store.Channel{{
				YouTubeID: "UC123", SourceURL: "https://example.invalid/@channel", Title: "Channel",
				IncludeLong: true, NotificationLevel: store.NotificationMedium,
				NotificationEnabledAt: &notificationEnabled,
			}},
		}},
		PreservedVideos: []store.Video{{
			YouTubeID: "video", ChannelYouTubeID: "UC123", Title: "Video",
			URL: "https://example.invalid/watch/video", PublishedAt: exportedAt.Add(-time.Hour),
			DiscoveredAt: exportedAt.Add(-time.Hour), LastSeenAt: exportedAt, Unseen: true,
		}},
		Reconciliations: []store.BackupReconciliation{{
			ChannelYouTubeID: "UC123", NotificationCutoff: exportedAt,
			SeenVideos: []store.BackupSeenVideo{{YouTubeID: "seen", WatchedAt: exportedAt.Add(-time.Minute)}},
		}},
	}}
	service := New(database)
	service.now = func() time.Time { return exportedAt }

	result, err := service.Export(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !result.ExportedAt.Equal(exportedAt) || len(result.Data) == 0 || result.Data[len(result.Data)-1] != '\n' {
		t.Fatalf("export = %#v", result)
	}
	var document DocumentV1
	if err := json.Unmarshal(result.Data, &document); err != nil {
		t.Fatal(err)
	}
	if document.Format != Format || document.Version != CurrentVersion ||
		len(document.Categories) != 1 || len(document.Categories[0].Channels) != 1 ||
		len(document.PreservedVideos) != 1 || len(document.Reconciliation) != 1 ||
		len(document.Reconciliation[0].SeenVideos) != 1 {
		t.Fatalf("document = %#v", document)
	}
	if database.exportedAt != exportedAt {
		t.Fatalf("snapshot exported at = %s, want %s", database.exportedAt, exportedAt)
	}
}

type stubSnapshotStore struct {
	snapshot   store.BackupSnapshot
	exportedAt time.Time
	err        error
}

func (s *stubSnapshotStore) BackupSnapshot(_ context.Context, exportedAt time.Time) (store.BackupSnapshot, error) {
	s.exportedAt = exportedAt
	return s.snapshot, s.err
}
