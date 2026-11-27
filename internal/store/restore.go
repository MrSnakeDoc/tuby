package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

func (s *Store) RestoreBackup(ctx context.Context, restore BackupRestore) error {
	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin backup restore: %w", err)
	}
	if err := restoreBackup(ctx, transaction, restore); err != nil {
		_ = transaction.Rollback()
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit backup restore: %w", err)
	}
	return nil
}

func restoreBackup(ctx context.Context, transaction *sql.Tx, restore BackupRestore) error {
	if err := clearBackupLibrary(ctx, transaction); err != nil {
		return err
	}
	categoryIDs, err := restoreBackupCategories(ctx, transaction, restore.Categories)
	if err != nil {
		return err
	}
	if err := restoreBackupChannels(ctx, transaction, restore, categoryIDs); err != nil {
		return err
	}
	if err := restoreBackupVideos(ctx, transaction, restore.PreservedVideos); err != nil {
		return err
	}
	for _, reconciliation := range restore.Reconciliations {
		if err := saveBackupReconciliation(transaction, reconciliation); err != nil {
			return err
		}
	}
	return nil
}

func clearBackupLibrary(ctx context.Context, transaction *sql.Tx) error {
	for _, statement := range []string{
		`DELETE FROM notification_outbox`,
		`DELETE FROM backup_reconciliations`,
		`DELETE FROM videos`,
		`DELETE FROM channels`,
		`DELETE FROM categories WHERE is_default = 0`,
	} {
		if _, err := transaction.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("clear library during backup restore: %w", err)
		}
	}
	return nil
}

func restoreBackupCategories(
	ctx context.Context,
	transaction *sql.Tx,
	categories []BackupRestoreCategory,
) ([]int64, error) {
	ids := make([]int64, 0, len(categories))
	for position, category := range categories {
		if category.IsDefault {
			if _, err := transaction.ExecContext(ctx,
				`UPDATE categories SET position = ? WHERE is_default = 1`, position+1,
			); err != nil {
				return nil, fmt.Errorf("position default backup category: %w", err)
			}
			ids = append(ids, DefaultCategoryID)
			continue
		}
		_, key, err := normalizeCategoryName(category.Name)
		if err != nil {
			return nil, err
		}
		result, err := transaction.ExecContext(ctx,
			`INSERT INTO categories(name, name_key, position) VALUES(?, ?, ?)`, category.Name, key, position+1,
		)
		if err != nil {
			return nil, fmt.Errorf("restore backup category %q: %w", category.Name, err)
		}
		categoryID, err := result.LastInsertId()
		if err != nil {
			return nil, fmt.Errorf("read restored backup category ID: %w", err)
		}
		ids = append(ids, categoryID)
	}
	return ids, nil
}

func restoreBackupChannels(
	ctx context.Context,
	transaction *sql.Tx,
	restore BackupRestore,
	categoryIDs []int64,
) error {
	for categoryIndex, category := range restore.Categories {
		for channelIndex, channel := range category.Channels {
			_, err := transaction.ExecContext(ctx, `
INSERT INTO channels(
    youtube_id, category_id, position, source_url, title, avatar_url,
    include_long, include_shorts, notification_level, notification_enabled_at,
    created_at, updated_at
) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				channel.YouTubeID, categoryIDs[categoryIndex], channelIndex+1,
				channel.SourceURL, channel.Title, channel.AvatarURL,
				channel.IncludeLong, channel.IncludeShorts, channel.NotificationLevel,
				formatOptionalTime(channel.NotificationEnabledAt),
				formatTime(restore.RestoredAt), formatTime(restore.RestoredAt),
			)
			if err != nil {
				return fmt.Errorf("restore backup channel %q: %w", channel.YouTubeID, err)
			}
		}
	}
	return nil
}

func restoreBackupVideos(ctx context.Context, transaction *sql.Tx, videos []Video) error {
	for _, video := range videos {
		_, err := transaction.ExecContext(ctx, `
INSERT INTO videos(
    youtube_id, channel_youtube_id, title, url, thumbnail_url,
    published_at, discovered_at, last_seen_at, unseen, watch_later,
    watched_at, duration_seconds, is_short
) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			video.YouTubeID, video.ChannelYouTubeID, video.Title, video.URL, video.ThumbnailURL,
			formatTime(video.PublishedAt), formatTime(video.DiscoveredAt), formatTime(video.LastSeenAt),
			video.Unseen, video.WatchLater, formatOptionalTime(video.WatchedAt),
			optionalInt64(video.DurationSeconds), video.IsShort,
		)
		if err != nil {
			return fmt.Errorf("restore backup video %q: %w", video.YouTubeID, err)
		}
	}
	return nil
}

func formatOptionalTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatTime(*value)
}

func optionalInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}
