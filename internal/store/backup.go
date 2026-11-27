package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"
)

func (s *Store) BackupSnapshot(ctx context.Context, exportedAt time.Time) (BackupSnapshot, error) {
	transaction, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return BackupSnapshot{}, fmt.Errorf("begin backup snapshot: %w", err)
	}
	snapshot, err := readBackupSnapshot(ctx, transaction, exportedAt.UTC())
	if err != nil {
		_ = transaction.Rollback()
		return BackupSnapshot{}, err
	}
	if err := transaction.Commit(); err != nil {
		return BackupSnapshot{}, fmt.Errorf("commit backup snapshot: %w", err)
	}
	return snapshot, nil
}

func readBackupSnapshot(ctx context.Context, transaction *sql.Tx, exportedAt time.Time) (BackupSnapshot, error) {
	categories, categoryIndexes, err := backupCategories(ctx, transaction)
	if err != nil {
		return BackupSnapshot{}, err
	}
	channelIDs, err := backupChannels(ctx, transaction, categories, categoryIndexes)
	if err != nil {
		return BackupSnapshot{}, err
	}
	preserved, err := backupPreservedVideos(ctx, transaction)
	if err != nil {
		return BackupSnapshot{}, err
	}
	reconciliations, err := backupReconciliationSnapshot(ctx, transaction, channelIDs, preserved, exportedAt)
	if err != nil {
		return BackupSnapshot{}, err
	}
	return BackupSnapshot{
		Categories: categories, PreservedVideos: preserved, Reconciliations: reconciliations,
	}, nil
}

func backupCategories(
	ctx context.Context,
	transaction *sql.Tx,
) ([]BackupCategory, map[int64]int, error) {
	rows, err := transaction.QueryContext(ctx, `
SELECT id, name, position, is_default FROM categories ORDER BY position, id`)
	if err != nil {
		return nil, nil, fmt.Errorf("list backup categories: %w", err)
	}
	defer func() { _ = rows.Close() }()
	categories := make([]BackupCategory, 0)
	indexes := make(map[int64]int)
	for rows.Next() {
		var category Category
		if err := rows.Scan(&category.ID, &category.Name, &category.Position, &category.IsDefault); err != nil {
			return nil, nil, fmt.Errorf("scan backup category: %w", err)
		}
		indexes[category.ID] = len(categories)
		categories = append(categories, BackupCategory{Category: category, Channels: []Channel{}})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate backup categories: %w", err)
	}
	return categories, indexes, nil
}

func backupChannels(
	ctx context.Context,
	transaction *sql.Tx,
	categories []BackupCategory,
	categoryIndexes map[int64]int,
) ([]string, error) {
	rows, err := transaction.QueryContext(ctx, `
SELECT c.youtube_id, c.source_url, c.title, c.avatar_url, c.feed_etag, c.feed_last_modified,
       c.last_checked_at, c.last_successful_sync_at, c.next_check_at, c.failure_count,
       c.last_error, c.include_long, c.include_shorts, c.notification_level, c.notification_enabled_at,
       c.category_id, c.position, c.created_at, c.updated_at
FROM channels c JOIN categories g ON g.id = c.category_id
ORDER BY g.position, g.id, c.position, c.youtube_id`)
	if err != nil {
		return nil, fmt.Errorf("list backup channels: %w", err)
	}
	defer func() { _ = rows.Close() }()
	channelIDs := make([]string, 0)
	for rows.Next() {
		channel, err := scanChannel(rows)
		if err != nil {
			return nil, fmt.Errorf("scan backup channel: %w", err)
		}
		index, exists := categoryIndexes[channel.CategoryID]
		if !exists {
			return nil, fmt.Errorf("backup channel %q has unknown category %d", channel.YouTubeID, channel.CategoryID)
		}
		categories[index].Channels = append(categories[index].Channels, channel)
		channelIDs = append(channelIDs, channel.YouTubeID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backup channels: %w", err)
	}
	return channelIDs, nil
}

func backupPreservedVideos(ctx context.Context, transaction *sql.Tx) ([]Video, error) {
	rows, err := transaction.QueryContext(ctx, `
SELECT youtube_id, channel_youtube_id, title, url, thumbnail_url,
       published_at, discovered_at, last_seen_at, unseen, watch_later, watched_at, is_short, duration_seconds
FROM videos WHERE unseen = 1 OR watch_later = 1
ORDER BY channel_youtube_id, published_at DESC, youtube_id`)
	if err != nil {
		return nil, fmt.Errorf("list preserved backup videos: %w", err)
	}
	defer func() { _ = rows.Close() }()
	result := make([]Video, 0)
	for rows.Next() {
		video, err := scanVideo(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, video)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate preserved backup videos: %w", err)
	}
	return result, nil
}

func backupReconciliationSnapshot(
	ctx context.Context,
	transaction *sql.Tx,
	channelIDs []string,
	preserved []Video,
	exportedAt time.Time,
) ([]BackupReconciliation, error) {
	pending, err := pendingBackupReconciliations(ctx, transaction)
	if err != nil {
		return nil, err
	}
	seen, err := storedSeenBackupVideos(ctx, transaction)
	if err != nil {
		return nil, err
	}
	preservedIDs := make(map[string]struct{}, len(preserved))
	for _, video := range preserved {
		preservedIDs[video.YouTubeID] = struct{}{}
	}
	result := make([]BackupReconciliation, 0, len(channelIDs))
	for _, channelID := range channelIDs {
		cutoff := exportedAt
		markers := make(map[string]time.Time)
		if value, exists := pending[channelID]; exists {
			cutoff = value.NotificationCutoff
			for _, video := range value.SeenVideos {
				markers[video.YouTubeID] = video.WatchedAt
			}
		}
		for _, video := range seen[channelID] {
			markers[video.YouTubeID] = video.WatchedAt
		}
		for videoID := range preservedIDs {
			delete(markers, videoID)
		}
		result = append(result, BackupReconciliation{
			ChannelYouTubeID: channelID, NotificationCutoff: cutoff,
			SeenVideos: sortedBackupSeenVideos(markers),
		})
	}
	return result, nil
}

func pendingBackupReconciliations(
	ctx context.Context,
	transaction *sql.Tx,
) (map[string]BackupReconciliation, error) {
	rows, err := transaction.QueryContext(ctx, `
SELECT r.channel_youtube_id, r.notification_cutoff, v.youtube_id, v.watched_at
FROM backup_reconciliations r
LEFT JOIN backup_seen_videos v ON v.channel_youtube_id = r.channel_youtube_id
ORDER BY r.channel_youtube_id, v.youtube_id`)
	if err != nil {
		return nil, fmt.Errorf("list pending backup reconciliations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	result := make(map[string]BackupReconciliation)
	for rows.Next() {
		var channelID, cutoff string
		var videoID, watchedAt sql.NullString
		if err := rows.Scan(&channelID, &cutoff, &videoID, &watchedAt); err != nil {
			return nil, fmt.Errorf("scan pending backup reconciliation: %w", err)
		}
		value, exists := result[channelID]
		if !exists {
			parsed, err := time.Parse(time.RFC3339Nano, cutoff)
			if err != nil {
				return nil, fmt.Errorf("parse pending backup cutoff: %w", err)
			}
			value = BackupReconciliation{
				ChannelYouTubeID: channelID, NotificationCutoff: parsed, SeenVideos: []BackupSeenVideo{},
			}
		}
		if videoID.Valid {
			parsed, err := time.Parse(time.RFC3339Nano, watchedAt.String)
			if err != nil {
				return nil, fmt.Errorf("parse pending backup seen time: %w", err)
			}
			value.SeenVideos = append(value.SeenVideos, BackupSeenVideo{YouTubeID: videoID.String, WatchedAt: parsed})
		}
		result[channelID] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending backup reconciliations: %w", err)
	}
	return result, nil
}

func storedSeenBackupVideos(
	ctx context.Context,
	transaction *sql.Tx,
) (map[string][]BackupSeenVideo, error) {
	rows, err := transaction.QueryContext(ctx, `
SELECT youtube_id, channel_youtube_id, watched_at
FROM videos
WHERE unseen = 0 AND watch_later = 0 AND watched_at IS NOT NULL
ORDER BY channel_youtube_id, youtube_id`)
	if err != nil {
		return nil, fmt.Errorf("list stored backup seen videos: %w", err)
	}
	defer func() { _ = rows.Close() }()
	result := make(map[string][]BackupSeenVideo)
	for rows.Next() {
		var video, channelID, watchedAt string
		if err := rows.Scan(&video, &channelID, &watchedAt); err != nil {
			return nil, fmt.Errorf("scan stored backup seen video: %w", err)
		}
		parsed, err := time.Parse(time.RFC3339Nano, watchedAt)
		if err != nil {
			return nil, fmt.Errorf("parse stored backup seen time: %w", err)
		}
		result[channelID] = append(result[channelID], BackupSeenVideo{YouTubeID: video, WatchedAt: parsed})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stored backup seen videos: %w", err)
	}
	return result, nil
}

func sortedBackupSeenVideos(values map[string]time.Time) []BackupSeenVideo {
	ids := make([]string, 0, len(values))
	for videoID := range values {
		ids = append(ids, videoID)
	}
	sort.Strings(ids)
	result := make([]BackupSeenVideo, 0, len(ids))
	for _, videoID := range ids {
		result = append(result, BackupSeenVideo{YouTubeID: videoID, WatchedAt: values[videoID]})
	}
	return result
}
