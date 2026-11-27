package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (s *Store) SaveBackupReconciliation(ctx context.Context, value BackupReconciliation) error {
	if err := validateBackupReconciliation(value); err != nil {
		return err
	}
	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin backup reconciliation save: %w", err)
	}
	if err := saveBackupReconciliation(transaction, value); err != nil {
		_ = transaction.Rollback()
		return err
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit backup reconciliation save: %w", err)
	}
	return nil
}

func (s *Store) BackupReconciliation(ctx context.Context, channelID string) (*BackupReconciliation, error) {
	row := s.db.QueryRowContext(ctx, `
SELECT channel_youtube_id, notification_cutoff
FROM backup_reconciliations WHERE channel_youtube_id = ?`, channelID)
	value, err := scanBackupReconciliation(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load backup reconciliation for channel %q: %w", channelID, err)
	}
	seen, err := listBackupSeenVideos(ctx, s.db, channelID)
	if err != nil {
		return nil, err
	}
	value.SeenVideos = seen
	return &value, nil
}

func (s *Store) BackupReconciliations(ctx context.Context) ([]BackupReconciliation, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT r.channel_youtube_id, r.notification_cutoff, v.youtube_id, v.watched_at
FROM backup_reconciliations r
LEFT JOIN backup_seen_videos v ON v.channel_youtube_id = r.channel_youtube_id
ORDER BY r.channel_youtube_id, v.youtube_id`)
	if err != nil {
		return nil, fmt.Errorf("list backup reconciliations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	result := make([]BackupReconciliation, 0)
	for rows.Next() {
		var channelID, cutoff string
		var videoID, watchedAt sql.NullString
		if err := rows.Scan(&channelID, &cutoff, &videoID, &watchedAt); err != nil {
			return nil, fmt.Errorf("scan backup reconciliation: %w", err)
		}
		if len(result) == 0 || result[len(result)-1].ChannelYouTubeID != channelID {
			parsedCutoff, err := time.Parse(time.RFC3339Nano, cutoff)
			if err != nil {
				return nil, fmt.Errorf("parse backup reconciliation cutoff: %w", err)
			}
			result = append(result, BackupReconciliation{
				ChannelYouTubeID: channelID, NotificationCutoff: parsedCutoff,
				SeenVideos: []BackupSeenVideo{},
			})
		}
		if videoID.Valid {
			parsedWatchedAt, err := time.Parse(time.RFC3339Nano, watchedAt.String)
			if err != nil {
				return nil, fmt.Errorf("parse backup seen video watched time: %w", err)
			}
			index := len(result) - 1
			result[index].SeenVideos = append(result[index].SeenVideos, BackupSeenVideo{
				YouTubeID: videoID.String, WatchedAt: parsedWatchedAt,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backup reconciliations: %w", err)
	}
	return result, nil
}

func saveBackupReconciliation(transaction *sql.Tx, value BackupReconciliation) error {
	if _, err := transaction.Exec(`DELETE FROM backup_reconciliations WHERE channel_youtube_id = ?`, value.ChannelYouTubeID); err != nil {
		return fmt.Errorf("replace backup reconciliation for channel %q: %w", value.ChannelYouTubeID, err)
	}
	if _, err := transaction.Exec(`
INSERT INTO backup_reconciliations(channel_youtube_id, notification_cutoff)
VALUES(?, ?)`, value.ChannelYouTubeID, formatTime(value.NotificationCutoff)); err != nil {
		return fmt.Errorf("save backup reconciliation for channel %q: %w", value.ChannelYouTubeID, err)
	}
	for _, seen := range value.SeenVideos {
		if _, err := transaction.Exec(`
INSERT INTO backup_seen_videos(youtube_id, channel_youtube_id, watched_at)
VALUES(?, ?, ?)`, seen.YouTubeID, value.ChannelYouTubeID, formatTime(seen.WatchedAt)); err != nil {
			return fmt.Errorf("save backup seen video %q: %w", seen.YouTubeID, err)
		}
	}
	return nil
}

func validateBackupReconciliation(value BackupReconciliation) error {
	if value.ChannelYouTubeID == "" {
		return fmt.Errorf("backup reconciliation channel ID must not be empty")
	}
	if value.NotificationCutoff.IsZero() {
		return fmt.Errorf("backup reconciliation cutoff must not be empty")
	}
	seen := make(map[string]struct{}, len(value.SeenVideos))
	for _, video := range value.SeenVideos {
		if video.YouTubeID == "" || video.WatchedAt.IsZero() {
			return fmt.Errorf("backup seen video identity and watched time must not be empty")
		}
		if _, exists := seen[video.YouTubeID]; exists {
			return fmt.Errorf("duplicate backup seen video %q", video.YouTubeID)
		}
		seen[video.YouTubeID] = struct{}{}
	}
	return nil
}

func scanBackupReconciliation(row rowScanner) (BackupReconciliation, error) {
	var value BackupReconciliation
	var cutoff string
	if err := row.Scan(&value.ChannelYouTubeID, &cutoff); err != nil {
		return BackupReconciliation{}, err
	}
	parsed, err := time.Parse(time.RFC3339Nano, cutoff)
	if err != nil {
		return BackupReconciliation{}, fmt.Errorf("parse backup reconciliation cutoff: %w", err)
	}
	value.NotificationCutoff = parsed
	value.SeenVideos = []BackupSeenVideo{}
	return value, nil
}

type backupSeenQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func listBackupSeenVideos(ctx context.Context, queryer backupSeenQueryer, channelID string) ([]BackupSeenVideo, error) {
	rows, err := queryer.QueryContext(ctx, `
SELECT youtube_id, watched_at FROM backup_seen_videos
WHERE channel_youtube_id = ? ORDER BY youtube_id`, channelID)
	if err != nil {
		return nil, fmt.Errorf("list backup seen videos for channel %q: %w", channelID, err)
	}
	defer func() { _ = rows.Close() }()
	result := make([]BackupSeenVideo, 0)
	for rows.Next() {
		var video BackupSeenVideo
		var watchedAt string
		if err := rows.Scan(&video.YouTubeID, &watchedAt); err != nil {
			return nil, fmt.Errorf("scan backup seen video: %w", err)
		}
		video.WatchedAt, err = time.Parse(time.RFC3339Nano, watchedAt)
		if err != nil {
			return nil, fmt.Errorf("parse backup seen video watched time: %w", err)
		}
		result = append(result, video)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backup seen videos: %w", err)
	}
	return result, nil
}
