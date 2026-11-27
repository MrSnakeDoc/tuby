package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MrSnakeDoc/tuby/internal/store"
	"github.com/MrSnakeDoc/tuby/internal/youtube"
)

const futureCutoffTolerance = 5 * time.Minute

var ErrInvalidBackup = errors.New("invalid backup")

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrInvalidBackup }

type ImportResult struct {
	Categories      int `json:"categories"`
	Channels        int `json:"channels"`
	PreservedVideos int `json:"preserved_videos"`
	SeenVideos      int `json:"seen_videos"`
}

type restoreStore interface {
	RestoreBackup(context.Context, store.BackupRestore) error
}

func (s *Service) Import(ctx context.Context, data []byte) (ImportResult, error) {
	document, err := decodeV1(data)
	if err != nil {
		return ImportResult{}, err
	}
	now := s.now().UTC()
	result, err := validateV1(document, now)
	if err != nil {
		return ImportResult{}, err
	}
	restore := restoreFromDocument(document, now)
	restorer, ok := s.store.(restoreStore)
	if !ok {
		return ImportResult{}, fmt.Errorf("backup restore is unavailable")
	}
	operation := func() error { return restorer.RestoreBackup(ctx, restore) }
	if err := s.coordinator.Exclusive(operation); err != nil {
		return ImportResult{}, fmt.Errorf("restore backup: %w", err)
	}
	return result, nil
}

func decodeV1(data []byte) (DocumentV1, error) {
	var raw json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&raw); err != nil {
		return DocumentV1{}, invalidBackup("Backup file is not valid JSON.")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return DocumentV1{}, invalidBackup("Backup file must contain exactly one JSON document.")
	}
	var header struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return DocumentV1{}, invalidBackup("Backup file is not a JSON object.")
	}
	if header.Format != Format {
		return DocumentV1{}, invalidBackup("This JSON file is not a Tuby backup.")
	}
	if header.Version != CurrentVersion {
		return DocumentV1{}, invalidBackup(fmt.Sprintf(
			"Unsupported backup version %d. This Tuby version supports version %d.",
			header.Version, CurrentVersion,
		))
	}
	var document DocumentV1
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&document); err != nil {
		return DocumentV1{}, invalidBackup("Backup contains unknown or malformed fields.")
	}
	return document, nil
}

func validateV1(document DocumentV1, now time.Time) (ImportResult, error) {
	if document.ExportedAt.IsZero() || document.ExportedAt.After(now.Add(futureCutoffTolerance)) {
		return ImportResult{}, invalidBackup("Backup export time is missing or too far in the future.")
	}
	if document.Categories == nil || document.PreservedVideos == nil || document.Reconciliation == nil {
		return ImportResult{}, invalidBackup("Backup collections must be JSON arrays.")
	}
	channels, err := validateCategories(document.Categories)
	if err != nil {
		return ImportResult{}, err
	}
	preserved, err := validatePreservedVideos(document.PreservedVideos, channels)
	if err != nil {
		return ImportResult{}, err
	}
	seenCount, err := validateReconciliations(document.Reconciliation, channels, preserved, now)
	if err != nil {
		return ImportResult{}, err
	}
	return ImportResult{
		Categories: len(document.Categories), Channels: len(channels),
		PreservedVideos: len(document.PreservedVideos), SeenVideos: seenCount,
	}, nil
}

func validateCategories(categories []CategoryV1) (map[string]struct{}, error) {
	if len(categories) == 0 {
		return nil, invalidBackup("Backup must contain the Uncategorized category.")
	}
	names := make(map[string]struct{}, len(categories))
	channels := make(map[string]struct{})
	defaultCount := 0
	for _, category := range categories {
		if category.Channels == nil {
			return nil, invalidBackup("Every category must contain a channels array.")
		}
		name := strings.Join(strings.Fields(category.Name), " ")
		if name == "" || name != category.Name || utf8.RuneCountInString(name) > store.MaxCategoryName {
			return nil, invalidBackup("Backup contains an invalid category name.")
		}
		key := strings.ToLower(name)
		if _, exists := names[key]; exists {
			return nil, invalidBackup("Backup contains duplicate categories.")
		}
		names[key] = struct{}{}
		if category.Default {
			defaultCount++
			if category.Name != "Uncategorized" {
				return nil, invalidBackup("The default category must be named Uncategorized.")
			}
		}
		if err := validateChannels(category.Channels, channels); err != nil {
			return nil, err
		}
	}
	if defaultCount != 1 {
		return nil, invalidBackup("Backup must contain exactly one default category.")
	}
	return channels, nil
}

func validateChannels(channels []ChannelV1, seen map[string]struct{}) error {
	for _, channel := range channels {
		if _, exists := seen[channel.YouTubeID]; exists {
			return invalidBackup("Backup contains a channel more than once.")
		}
		if err := validateChannelV1(channel); err != nil {
			return err
		}
		seen[channel.YouTubeID] = struct{}{}
	}
	return nil
}

func validateChannelV1(channel ChannelV1) error {
	reference, err := youtube.NormalizeChannelReference(channel.YouTubeID)
	if err != nil || reference.ID != channel.YouTubeID {
		return invalidBackup("Backup contains an invalid YouTube channel ID.")
	}
	source, sourceErr := youtube.NormalizeChannelReference(channel.SourceURL)
	if sourceErr != nil || source.ID != "" && source.ID != channel.YouTubeID || strings.TrimSpace(channel.Title) == "" {
		return invalidBackup(fmt.Sprintf("Channel %s has invalid metadata.", channel.YouTubeID))
	}
	if !channel.IncludeLong && !channel.IncludeShorts {
		return invalidBackup(fmt.Sprintf("Channel %s must enable Long or Shorts.", channel.YouTubeID))
	}
	if !validNotificationSettings(channel) {
		return invalidBackup(fmt.Sprintf("Channel %s has invalid notification settings.", channel.YouTubeID))
	}
	return nil
}

func validNotificationSettings(channel ChannelV1) bool {
	level := store.NotificationLevel(channel.NotificationLevel)
	if !level.Valid() || channel.NotificationEnabledAt != nil && channel.NotificationEnabledAt.IsZero() {
		return false
	}
	return level == store.NotificationOff && channel.NotificationEnabledAt == nil ||
		level != store.NotificationOff && channel.NotificationEnabledAt != nil
}

func validatePreservedVideos(videos []PreservedVideoV1, channels map[string]struct{}) (map[string]struct{}, error) {
	seen := make(map[string]struct{}, len(videos))
	for _, video := range videos {
		if _, exists := seen[video.YouTubeID]; exists {
			return nil, invalidBackup("Backup contains a preserved video more than once.")
		}
		if err := validatePreservedVideoV1(video, channels); err != nil {
			return nil, err
		}
		seen[video.YouTubeID] = struct{}{}
	}
	return seen, nil
}

func validatePreservedVideoV1(video PreservedVideoV1, channels map[string]struct{}) error {
	if _, exists := channels[video.ChannelYouTubeID]; !exists {
		return invalidBackup(fmt.Sprintf("Video %s references an unknown channel.", video.YouTubeID))
	}
	if strings.TrimSpace(video.YouTubeID) == "" || strings.TrimSpace(video.Title) == "" ||
		strings.TrimSpace(video.URL) == "" || video.PublishedAt.IsZero() ||
		video.DiscoveredAt.IsZero() || video.LastSeenAt.IsZero() {
		return invalidBackup("Backup contains a preserved video with incomplete metadata.")
	}
	if !video.Unseen && !video.WatchLater {
		return invalidBackup(fmt.Sprintf("Video %s is neither Missed nor Watch later.", video.YouTubeID))
	}
	if video.Unseen && video.WatchedAt != nil || !video.Unseen && video.WatchedAt == nil {
		return invalidBackup(fmt.Sprintf("Video %s has an inconsistent watched state.", video.YouTubeID))
	}
	if video.DurationSeconds != nil && *video.DurationSeconds <= 0 {
		return invalidBackup(fmt.Sprintf("Video %s has an invalid duration.", video.YouTubeID))
	}
	return nil
}

func validateReconciliations(
	values []ReconciliationV1,
	channels, preserved map[string]struct{},
	now time.Time,
) (int, error) {
	if len(values) != len(channels) {
		return 0, invalidBackup("Backup must contain one reconciliation entry per channel.")
	}
	seenChannels := make(map[string]struct{}, len(values))
	seenVideos := make(map[string]struct{})
	for _, value := range values {
		if value.SeenVideos == nil {
			return 0, invalidBackup("Every reconciliation entry must contain a seen_videos array.")
		}
		if _, exists := channels[value.ChannelYouTubeID]; !exists {
			return 0, invalidBackup("Backup reconciliation references an unknown channel.")
		}
		if _, exists := seenChannels[value.ChannelYouTubeID]; exists {
			return 0, invalidBackup("Backup contains duplicate reconciliation entries.")
		}
		if value.NotificationCutoff.IsZero() || value.NotificationCutoff.After(now.Add(futureCutoffTolerance)) {
			return 0, invalidBackup("Backup contains a notification cutoff too far in the future.")
		}
		seenChannels[value.ChannelYouTubeID] = struct{}{}
		for _, video := range value.SeenVideos {
			if strings.TrimSpace(video.YouTubeID) == "" || video.WatchedAt.IsZero() {
				return 0, invalidBackup("Backup contains an incomplete seen video marker.")
			}
			if _, exists := preserved[video.YouTubeID]; exists {
				return 0, invalidBackup("A video cannot be both preserved and a seen marker.")
			}
			if _, exists := seenVideos[video.YouTubeID]; exists {
				return 0, invalidBackup("Backup contains a seen video marker more than once.")
			}
			seenVideos[video.YouTubeID] = struct{}{}
		}
	}
	return len(seenVideos), nil
}

func restoreFromDocument(document DocumentV1, restoredAt time.Time) store.BackupRestore {
	restore := store.BackupRestore{
		Categories:      make([]store.BackupRestoreCategory, 0, len(document.Categories)),
		PreservedVideos: make([]store.Video, 0, len(document.PreservedVideos)),
		Reconciliations: make([]store.BackupReconciliation, 0, len(document.Reconciliation)),
		RestoredAt:      restoredAt,
	}
	for _, category := range document.Categories {
		value := store.BackupRestoreCategory{
			Name: category.Name, IsDefault: category.Default,
			Channels: make([]store.Channel, 0, len(category.Channels)),
		}
		for _, channel := range category.Channels {
			value.Channels = append(value.Channels, store.Channel{
				YouTubeID: channel.YouTubeID, SourceURL: channel.SourceURL, Title: channel.Title,
				AvatarURL: channel.AvatarURL, IncludeLong: channel.IncludeLong, IncludeShorts: channel.IncludeShorts,
				NotificationLevel:     store.NotificationLevel(channel.NotificationLevel),
				NotificationEnabledAt: channel.NotificationEnabledAt,
			})
		}
		restore.Categories = append(restore.Categories, value)
	}
	for _, video := range document.PreservedVideos {
		restore.PreservedVideos = append(restore.PreservedVideos, store.Video{
			YouTubeID: video.YouTubeID, ChannelYouTubeID: video.ChannelYouTubeID,
			Title: video.Title, URL: video.URL, ThumbnailURL: video.ThumbnailURL,
			PublishedAt: video.PublishedAt, DiscoveredAt: video.DiscoveredAt, LastSeenAt: video.LastSeenAt,
			Unseen: video.Unseen, WatchLater: video.WatchLater, WatchedAt: video.WatchedAt,
			DurationSeconds: video.DurationSeconds, IsShort: video.IsShort,
		})
	}
	for _, reconciliation := range document.Reconciliation {
		value := store.BackupReconciliation{
			ChannelYouTubeID:   reconciliation.ChannelYouTubeID,
			NotificationCutoff: reconciliation.NotificationCutoff,
			SeenVideos:         make([]store.BackupSeenVideo, 0, len(reconciliation.SeenVideos)),
		}
		for _, video := range reconciliation.SeenVideos {
			value.SeenVideos = append(value.SeenVideos, store.BackupSeenVideo{
				YouTubeID: video.YouTubeID, WatchedAt: video.WatchedAt,
			})
		}
		restore.Reconciliations = append(restore.Reconciliations, value)
	}
	return restore
}

func invalidBackup(message string) error { return &ValidationError{Message: message} }
