package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRestoreBackupAtomicallyReplacesLibraryAndClearsOperationalState(t *testing.T) {
	database := openStore(t, filepath.Join(t.TempDir(), "tuby.sqlite"))
	t.Cleanup(func() { closeStore(t, database) })
	seedLibraryBeforeRestore(t, database)
	restore := backupRestoreFixture()
	if err := database.RestoreBackup(context.Background(), restore); err != nil {
		t.Fatal(err)
	}
	assertRestoredLibrary(t, database)
}

func assertRestoredLibrary(t *testing.T, database *Store) {
	t.Helper()
	if _, err := database.Channel(context.Background(), "UC-old"); err == nil {
		t.Fatal("old channel survived backup restore")
	}
	channel, err := database.Channel(context.Background(), "UCHnyfMqiRRG1u-2MsSQLbXA")
	if err != nil {
		t.Fatal(err)
	}
	if channel.FeedETag != "" || channel.FeedLastModified != "" || channel.LastCheckedAt != nil ||
		channel.NextCheckAt != nil || channel.FailureCount != 0 || channel.LastError != "" {
		t.Fatalf("restored channel retained operational state: %#v", channel)
	}
	videos, err := database.ChannelVideos(context.Background(), channel.YouTubeID)
	if err != nil {
		t.Fatal(err)
	}
	if len(videos) != 1 || videos[0].YouTubeID != "video-restored" || !videos[0].Unseen {
		t.Fatalf("restored videos = %#v", videos)
	}
	reconciliation, err := database.BackupReconciliation(context.Background(), channel.YouTubeID)
	if err != nil || reconciliation == nil || len(reconciliation.SeenVideos) != 1 {
		t.Fatalf("restored reconciliation = %#v, %v", reconciliation, err)
	}
	assertOutboxEmpty(t, database)
}

func TestRestoreBackupRollsBackAfterExistingDataWasDeleted(t *testing.T) {
	database := openStore(t, filepath.Join(t.TempDir(), "tuby.sqlite"))
	t.Cleanup(func() { closeStore(t, database) })
	seedLibraryBeforeRestore(t, database)
	if _, err := database.db.Exec(`
CREATE TRIGGER reject_restored_video BEFORE INSERT ON videos
WHEN NEW.youtube_id = 'video-restored'
BEGIN SELECT RAISE(ABORT, 'reject restore'); END;`); err != nil {
		t.Fatal(err)
	}
	if err := database.RestoreBackup(context.Background(), backupRestoreFixture()); err == nil {
		t.Fatal("backup restore succeeded despite injected SQL failure")
	}
	if _, err := database.Channel(context.Background(), "UC-old"); err != nil {
		t.Fatalf("old channel was not restored by rollback: %v", err)
	}
	videos, err := database.ChannelVideos(context.Background(), "UC-old")
	if err != nil || len(videos) != 1 || videos[0].YouTubeID != "video-old" {
		t.Fatalf("old videos after rollback = %#v, %v", videos, err)
	}
	entries, err := database.PendingNotifications(context.Background())
	if err != nil || len(entries) != 1 {
		t.Fatalf("outbox after rollback = %#v, %v", entries, err)
	}
}

func seedLibraryBeforeRestore(t *testing.T, database *Store) {
	t.Helper()
	now := time.Date(2026, time.November, 27, 8, 0, 0, 0, time.UTC)
	video := Video{
		YouTubeID: "video-old", ChannelYouTubeID: "UC-old", Title: "Old video",
		URL: "https://youtube.com/watch?v=video-old", PublishedAt: now,
	}
	if err := database.SaveSync(context.Background(), ChannelSync{
		Channel:            Channel{YouTubeID: "UC-old", SourceURL: "https://youtube.com/@old", Title: "Old"},
		Videos:             []Video{video},
		NotificationEvents: map[string]NotificationEvent{"video-old": notificationEvent(video)},
	}); err != nil {
		t.Fatal(err)
	}
}

func backupRestoreFixture() BackupRestore {
	restoredAt := time.Date(2026, time.November, 27, 9, 0, 0, 0, time.UTC)
	channelID := "UCHnyfMqiRRG1u-2MsSQLbXA"
	return BackupRestore{
		RestoredAt: restoredAt,
		Categories: []BackupRestoreCategory{{
			Name: "Uncategorized", IsDefault: true,
			Channels: []Channel{{
				YouTubeID: channelID, SourceURL: "https://youtube.com/@veritasium",
				Title: "Veritasium", IncludeLong: true, NotificationLevel: NotificationOff,
			}},
		}},
		PreservedVideos: []Video{{
			YouTubeID: "video-restored", ChannelYouTubeID: channelID, Title: "Restored",
			URL:         "https://youtube.com/watch?v=video-restored",
			PublishedAt: restoredAt.Add(-time.Hour), DiscoveredAt: restoredAt.Add(-time.Hour),
			LastSeenAt: restoredAt, Unseen: true,
		}},
		Reconciliations: []BackupReconciliation{{
			ChannelYouTubeID: channelID, NotificationCutoff: restoredAt.Add(-30 * time.Minute),
			SeenVideos: []BackupSeenVideo{{YouTubeID: "video-seen", WatchedAt: restoredAt.Add(-time.Hour)}},
		}},
	}
}
