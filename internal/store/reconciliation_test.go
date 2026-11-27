package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestSaveAndListBackupReconciliations(t *testing.T) {
	database := openStore(t, filepath.Join(t.TempDir(), "tuby.sqlite"))
	t.Cleanup(func() { closeStore(t, database) })
	saveReconciliationChannel(t, database)
	cutoff := time.Date(2026, time.November, 27, 8, 30, 0, 0, time.UTC)
	watchedAt := cutoff.Add(-time.Hour)
	want := BackupReconciliation{
		ChannelYouTubeID: "UC123", NotificationCutoff: cutoff,
		SeenVideos: []BackupSeenVideo{{YouTubeID: "seen", WatchedAt: watchedAt}},
	}
	if err := database.SaveBackupReconciliation(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	got, err := database.BackupReconciliation(context.Background(), "UC123")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.ChannelYouTubeID != want.ChannelYouTubeID ||
		!got.NotificationCutoff.Equal(cutoff) || len(got.SeenVideos) != 1 ||
		got.SeenVideos[0].YouTubeID != "seen" || !got.SeenVideos[0].WatchedAt.Equal(watchedAt) {
		t.Fatalf("backup reconciliation = %#v, want %#v", got, want)
	}
	values, err := database.BackupReconciliations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 1 || len(values[0].SeenVideos) != 1 {
		t.Fatalf("backup reconciliations = %#v", values)
	}
}

func TestDeleteChannelCascadesBackupReconciliation(t *testing.T) {
	database := openStore(t, filepath.Join(t.TempDir(), "tuby.sqlite"))
	t.Cleanup(func() { closeStore(t, database) })
	saveReconciliationChannel(t, database)
	if err := database.SaveBackupReconciliation(context.Background(), BackupReconciliation{
		ChannelYouTubeID: "UC123", NotificationCutoff: time.Now().UTC(),
		SeenVideos: []BackupSeenVideo{{YouTubeID: "seen", WatchedAt: time.Now().UTC()}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := database.DeleteChannel(context.Background(), "UC123"); err != nil {
		t.Fatal(err)
	}
	value, err := database.BackupReconciliation(context.Background(), "UC123")
	if err != nil || value != nil {
		t.Fatalf("backup reconciliation after channel deletion = %#v, %v", value, err)
	}
}

func saveReconciliationChannel(t *testing.T, database *Store) {
	t.Helper()
	if err := database.SaveChannel(context.Background(), Channel{
		YouTubeID: "UC123", SourceURL: "https://youtube.com/channel/UC123", Title: "UC123",
	}); err != nil {
		t.Fatal(err)
	}
}
