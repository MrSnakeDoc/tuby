package backup

import "time"

const (
	Format         = "tuby-backup"
	CurrentVersion = 1
)

// DocumentV1 is the durable, portable backup contract. Its field order is
// intentional so human-readable exports start with their identity and version.
type DocumentV1 struct {
	Format          string             `json:"format"`
	Version         int                `json:"version"`
	ExportedAt      time.Time          `json:"exported_at"`
	Categories      []CategoryV1       `json:"categories"`
	PreservedVideos []PreservedVideoV1 `json:"preserved_videos"`
	Reconciliation  []ReconciliationV1 `json:"reconciliation"`
}

type CategoryV1 struct {
	Name     string      `json:"name"`
	Default  bool        `json:"default"`
	Channels []ChannelV1 `json:"channels"`
}

type ChannelV1 struct {
	YouTubeID             string     `json:"youtube_id"`
	SourceURL             string     `json:"source_url"`
	Title                 string     `json:"title"`
	AvatarURL             string     `json:"avatar_url"`
	IncludeLong           bool       `json:"include_long"`
	IncludeShorts         bool       `json:"include_shorts"`
	NotificationLevel     string     `json:"notification_level"`
	NotificationEnabledAt *time.Time `json:"notification_enabled_at"`
}

type PreservedVideoV1 struct {
	YouTubeID        string     `json:"youtube_id"`
	ChannelYouTubeID string     `json:"channel_youtube_id"`
	Title            string     `json:"title"`
	URL              string     `json:"url"`
	ThumbnailURL     string     `json:"thumbnail_url"`
	PublishedAt      time.Time  `json:"published_at"`
	DiscoveredAt     time.Time  `json:"discovered_at"`
	LastSeenAt       time.Time  `json:"last_seen_at"`
	Unseen           bool       `json:"unseen"`
	WatchLater       bool       `json:"watch_later"`
	WatchedAt        *time.Time `json:"watched_at"`
	DurationSeconds  *int64     `json:"duration_seconds"`
	IsShort          bool       `json:"is_short"`
}

type ReconciliationV1 struct {
	ChannelYouTubeID   string        `json:"channel_youtube_id"`
	NotificationCutoff time.Time     `json:"notification_cutoff"`
	SeenVideos         []SeenVideoV1 `json:"seen_videos"`
}

type SeenVideoV1 struct {
	YouTubeID string    `json:"youtube_id"`
	WatchedAt time.Time `json:"watched_at"`
}

func NewV1(exportedAt time.Time) DocumentV1 {
	return DocumentV1{
		Format: Format, Version: CurrentVersion, ExportedAt: exportedAt.UTC(),
		Categories: []CategoryV1{}, PreservedVideos: []PreservedVideoV1{},
		Reconciliation: []ReconciliationV1{},
	}
}
