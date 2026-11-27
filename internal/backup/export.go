package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MrSnakeDoc/tuby/internal/store"
)

type snapshotStore interface {
	BackupSnapshot(context.Context, time.Time) (store.BackupSnapshot, error)
}

type Export struct {
	Data       []byte
	ExportedAt time.Time
}

type Service struct {
	store       snapshotStore
	coordinator *Coordinator
	now         func() time.Time
}

func New(database snapshotStore, coordinators ...*Coordinator) *Service {
	var coordinator *Coordinator
	if len(coordinators) > 0 {
		coordinator = coordinators[0]
	}
	return &Service{store: database, coordinator: coordinator, now: time.Now}
}

func (s *Service) Export(ctx context.Context) (Export, error) {
	exportedAt := s.now().UTC()
	snapshot, err := s.store.BackupSnapshot(ctx, exportedAt)
	if err != nil {
		return Export{}, fmt.Errorf("read backup snapshot: %w", err)
	}
	document := documentFromSnapshot(snapshot, exportedAt)
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return Export{}, fmt.Errorf("encode backup: %w", err)
	}
	return Export{Data: append(data, '\n'), ExportedAt: exportedAt}, nil
}

func documentFromSnapshot(snapshot store.BackupSnapshot, exportedAt time.Time) DocumentV1 {
	document := NewV1(exportedAt)
	document.Categories = make([]CategoryV1, 0, len(snapshot.Categories))
	for _, category := range snapshot.Categories {
		value := CategoryV1{
			Name: category.Category.Name, Default: category.Category.IsDefault,
			Channels: make([]ChannelV1, 0, len(category.Channels)),
		}
		for _, channel := range category.Channels {
			value.Channels = append(value.Channels, channelV1(channel))
		}
		document.Categories = append(document.Categories, value)
	}
	document.PreservedVideos = make([]PreservedVideoV1, 0, len(snapshot.PreservedVideos))
	for _, video := range snapshot.PreservedVideos {
		document.PreservedVideos = append(document.PreservedVideos, preservedVideoV1(video))
	}
	document.Reconciliation = make([]ReconciliationV1, 0, len(snapshot.Reconciliations))
	for _, reconciliation := range snapshot.Reconciliations {
		document.Reconciliation = append(document.Reconciliation, reconciliationV1(reconciliation))
	}
	return document
}

func channelV1(value store.Channel) ChannelV1 {
	return ChannelV1{
		YouTubeID: value.YouTubeID, SourceURL: value.SourceURL, Title: value.Title,
		AvatarURL: value.AvatarURL, IncludeLong: value.IncludeLong, IncludeShorts: value.IncludeShorts,
		NotificationLevel: string(value.NotificationLevel), NotificationEnabledAt: value.NotificationEnabledAt,
	}
}

func preservedVideoV1(value store.Video) PreservedVideoV1 {
	return PreservedVideoV1{
		YouTubeID: value.YouTubeID, ChannelYouTubeID: value.ChannelYouTubeID,
		Title: value.Title, URL: value.URL, ThumbnailURL: value.ThumbnailURL,
		PublishedAt: value.PublishedAt, DiscoveredAt: value.DiscoveredAt, LastSeenAt: value.LastSeenAt,
		Unseen: value.Unseen, WatchLater: value.WatchLater, WatchedAt: value.WatchedAt,
		DurationSeconds: value.DurationSeconds, IsShort: value.IsShort,
	}
}

func reconciliationV1(value store.BackupReconciliation) ReconciliationV1 {
	result := ReconciliationV1{
		ChannelYouTubeID: value.ChannelYouTubeID, NotificationCutoff: value.NotificationCutoff,
		SeenVideos: make([]SeenVideoV1, 0, len(value.SeenVideos)),
	}
	for _, video := range value.SeenVideos {
		result.SeenVideos = append(result.SeenVideos, SeenVideoV1{
			YouTubeID: video.YouTubeID, WatchedAt: video.WatchedAt,
		})
	}
	return result
}
