package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupSnapshotPreservesOrderAndSelectedVideoState(t *testing.T) {
	database := openStore(t, filepath.Join(t.TempDir(), "tuby.sqlite"))
	t.Cleanup(func() { closeStore(t, database) })
	now, pendingCutoff := prepareBackupSnapshot(t, database)
	snapshot, err := database.BackupSnapshot(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	assertBackupCategoryOrder(t, snapshot)
	assertBackupPreservedVideos(t, snapshot)
	assertBackupReconciliations(t, snapshot, now, pendingCutoff)
}

func prepareBackupSnapshot(t *testing.T, database *Store) (time.Time, time.Time) {
	t.Helper()
	ctx := context.Background()
	tech, err := database.CreateCategory(ctx, "Tech")
	if err != nil {
		t.Fatal(err)
	}
	for _, channel := range []Channel{
		{YouTubeID: "UC-default", CategoryID: DefaultCategoryID, SourceURL: "https://youtube.com/@default", Title: "Default", IncludeLong: true},
		{YouTubeID: "UC-tech", CategoryID: tech.ID, SourceURL: "https://youtube.com/@tech", Title: "Tech", IncludeLong: true},
	} {
		if err := database.SaveChannel(ctx, channel); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.SaveLibraryOrder(ctx, []CategoryOrder{
		{CategoryID: tech.ID, ChannelIDs: []string{"UC-tech"}},
		{CategoryID: DefaultCategoryID, ChannelIDs: []string{"UC-default"}},
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.November, 27, 8, 30, 0, 0, time.UTC)
	for _, video := range []Video{
		backupTestVideo("missed", "UC-tech", now.Add(-3*time.Hour)),
		backupTestVideo("later", "UC-tech", now.Add(-2*time.Hour)),
		backupTestVideo("seen", "UC-default", now.Add(-time.Hour)),
		backupTestVideo("ordinary", "UC-default", now),
	} {
		if err := database.SaveVideo(ctx, video); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.MarkVideoWatched(ctx, "later"); err != nil {
		t.Fatal(err)
	}
	if err := database.SetVideoWatchLater(ctx, "later", true); err != nil {
		t.Fatal(err)
	}
	if err := database.MarkVideoWatched(ctx, "seen"); err != nil {
		t.Fatal(err)
	}
	if err := database.MarkVideoWatched(ctx, "ordinary"); err != nil {
		t.Fatal(err)
	}
	pendingCutoff := now.Add(-24 * time.Hour)
	if err := database.SaveBackupReconciliation(ctx, BackupReconciliation{
		ChannelYouTubeID: "UC-default", NotificationCutoff: pendingCutoff,
		SeenVideos: []BackupSeenVideo{
			{YouTubeID: "pending-only", WatchedAt: now.Add(-4 * time.Hour)},
			{YouTubeID: "later", WatchedAt: now.Add(-5 * time.Hour)},
			{YouTubeID: "seen", WatchedAt: now.Add(-6 * time.Hour)},
		},
	}); err != nil {
		t.Fatal(err)
	}
	return now, pendingCutoff
}

func assertBackupCategoryOrder(t *testing.T, snapshot BackupSnapshot) {
	t.Helper()
	if len(snapshot.Categories) != 2 || snapshot.Categories[0].Category.Name != "Tech" ||
		len(snapshot.Categories[0].Channels) != 1 || snapshot.Categories[0].Channels[0].YouTubeID != "UC-tech" ||
		snapshot.Categories[1].Category.Name != "Uncategorized" {
		t.Fatalf("backup categories = %#v", snapshot.Categories)
	}
}

func assertBackupPreservedVideos(t *testing.T, snapshot BackupSnapshot) {
	t.Helper()
	if len(snapshot.PreservedVideos) != 2 ||
		!hasBackupVideo(snapshot.PreservedVideos, "missed") || !hasBackupVideo(snapshot.PreservedVideos, "later") {
		t.Fatalf("preserved videos = %#v", snapshot.PreservedVideos)
	}
}

func assertBackupReconciliations(t *testing.T, snapshot BackupSnapshot, now, pendingCutoff time.Time) {
	t.Helper()
	if len(snapshot.Reconciliations) != 2 || snapshot.Reconciliations[0].ChannelYouTubeID != "UC-tech" ||
		!snapshot.Reconciliations[0].NotificationCutoff.Equal(now) ||
		snapshot.Reconciliations[1].ChannelYouTubeID != "UC-default" ||
		!snapshot.Reconciliations[1].NotificationCutoff.Equal(pendingCutoff) {
		t.Fatalf("backup reconciliations = %#v", snapshot.Reconciliations)
	}
	defaultSeen := snapshot.Reconciliations[1].SeenVideos
	if len(defaultSeen) != 3 || defaultSeen[0].YouTubeID != "ordinary" ||
		defaultSeen[1].YouTubeID != "pending-only" || defaultSeen[2].YouTubeID != "seen" {
		t.Fatalf("default seen markers = %#v", defaultSeen)
	}
}

func backupTestVideo(id, channelID string, published time.Time) Video {
	return Video{
		YouTubeID: id, ChannelYouTubeID: channelID, Title: id,
		URL: "https://youtube.com/watch?v=" + id, ThumbnailURL: "https://example.com/" + id + ".jpg",
		PublishedAt: published,
	}
}

func hasBackupVideo(videos []Video, videoID string) bool {
	for _, video := range videos {
		if video.YouTubeID == videoID {
			return true
		}
	}
	return false
}
