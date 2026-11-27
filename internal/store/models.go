package store

import "time"

type Channel struct {
	YouTubeID             string
	CategoryID            int64
	Position              int
	SourceURL             string
	Title                 string
	AvatarURL             string
	FeedETag              string
	FeedLastModified      string
	LastCheckedAt         *time.Time
	LastSuccessfulSync    *time.Time
	NextCheckAt           *time.Time
	FailureCount          int
	LastError             string
	IncludeLong           bool
	IncludeShorts         bool
	NotificationLevel     NotificationLevel
	NotificationEnabledAt *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type Category struct {
	ID        int64
	Name      string
	Position  int
	IsDefault bool
}

type Video struct {
	YouTubeID        string
	ChannelYouTubeID string
	Title            string
	URL              string
	ThumbnailURL     string
	PublishedAt      time.Time
	DiscoveredAt     time.Time
	LastSeenAt       time.Time
	Unseen           bool
	WatchLater       bool
	WatchedAt        *time.Time
	DurationSeconds  *int64
	IsShort          bool
}

type ChannelSummary struct {
	Channel
	VideoCount    int
	UnseenCount   int
	ImageURL      string
	ThumbnailURLs []string
}

type BackupReconciliation struct {
	ChannelYouTubeID   string
	NotificationCutoff time.Time
	SeenVideos         []BackupSeenVideo
}

type BackupSeenVideo struct {
	YouTubeID string
	WatchedAt time.Time
}

type BackupSnapshot struct {
	Categories      []BackupCategory
	PreservedVideos []Video
	Reconciliations []BackupReconciliation
}

type BackupCategory struct {
	Category Category
	Channels []Channel
}

type BackupRestore struct {
	Categories      []BackupRestoreCategory
	PreservedVideos []Video
	Reconciliations []BackupReconciliation
	RestoredAt      time.Time
}

type BackupRestoreCategory struct {
	Name      string
	IsDefault bool
	Channels  []Channel
}
