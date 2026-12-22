package app

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/wm1634208243/PicDock/internal/storage"
)

type storageUsage struct {
	StoredBytes    int64 `json:"stored_bytes"`
	StoredObjects  int64 `json:"stored_objects"`
	MonthlyBytes   int64 `json:"monthly_bytes"`
	MonthlyObjects int64 `json:"monthly_objects"`
}

func monthStartUTC(now time.Time) time.Time {
	year, month, _ := now.UTC().Date()
	return time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
}

// Provider storage keeps trashed and in-flight objects until cleanup finishes,
// so every database record conservatively counts toward the configured limit.
func (s *Server) storageUsage(ctx context.Context, storageID string, periodStart time.Time) (storageUsage, error) {
	var usage storageUsage
	err := s.db.QueryRow(ctx, `
SELECT
       COALESCE(SUM(size + live_video_size), 0),
       COUNT(*)
FROM images
WHERE storage_id = $1`, storageID).Scan(&usage.StoredBytes, &usage.StoredObjects)
	if err != nil {
		return usage, err
	}
	// Seed the current period from image metadata once, then retain attempted
	// writes in the usage table even if a failed upload record is cleaned up.
	if _, err = s.db.Exec(ctx, `
INSERT INTO storage_quota_usage(storage_id, period_start, objects, bytes)
SELECT $1, $2,
       COUNT(*) + COUNT(NULLIF(live_video_key, '')),
       COALESCE(SUM(size + live_video_size), 0)
FROM images
WHERE storage_id = $1 AND created_at >= $2
ON CONFLICT (storage_id, period_start) DO NOTHING`, storageID, periodStart); err != nil {
		return usage, err
	}
	err = s.db.QueryRow(ctx, `
SELECT objects, bytes
FROM storage_quota_usage
WHERE storage_id = $1 AND period_start = $2`, storageID, periodStart).Scan(&usage.MonthlyObjects, &usage.MonthlyBytes)
	return usage, err
}

func quotaExceeded(config storage.Config, usage storageUsage, incomingBytes, incomingObjects int64) error {
	if !config.QuotaEnabled || incomingBytes < 0 || incomingObjects < 0 {
		return nil
	}
	if usage.StoredBytes > config.MaxStorageBytes || config.MaxStorageBytes-usage.StoredBytes < incomingBytes {
		return fmt.Errorf(
			"storage quota exceeded: storing %d bytes, adding %d bytes, limit %d bytes",
			usage.StoredBytes, incomingBytes, config.MaxStorageBytes,
		)
	}
	if config.MaxMonthlyUploadObjects > 0 &&
		(usage.MonthlyObjects > config.MaxMonthlyUploadObjects || config.MaxMonthlyUploadObjects-usage.MonthlyObjects < incomingObjects) {
		return fmt.Errorf(
			"monthly upload quota exceeded: used %d objects, adding %d objects, limit %d objects",
			usage.MonthlyObjects, incomingObjects, config.MaxMonthlyUploadObjects,
		)
	}
	return nil
}

// Row-level locking keeps concurrent PicDock uploads from racing past the limit.
func (s *Server) enforceStorageQuotaTx(ctx context.Context, tx pgx.Tx, config storage.Config, storageID string, incomingBytes, incomingObjects int64) error {
	if !config.QuotaEnabled {
		return nil
	}
	var locked int
	if err := tx.QueryRow(ctx, "SELECT 1 FROM storages WHERE id=$1 FOR UPDATE", storageID).Scan(&locked); err != nil {
		return err
	}
	usage, err := s.storageUsage(ctx, storageID, monthStartUTC(time.Now()))
	if err != nil {
		return err
	}
	if err := quotaExceeded(config, usage, incomingBytes, incomingObjects); err != nil {
		return err
	}
	// Reserve before talking to the provider. Keeping failed-attempt usage is
	// intentional: a rejected or interrupted provider write may still have been
	// metered as a Class A operation.
	_, err = tx.Exec(ctx, `
INSERT INTO storage_quota_usage(storage_id, period_start, objects, bytes)
VALUES ($1, $2, $3, $4)
ON CONFLICT (storage_id, period_start) DO UPDATE
SET objects = storage_quota_usage.objects + EXCLUDED.objects,
    bytes = storage_quota_usage.bytes + EXCLUDED.bytes`, storageID, monthStartUTC(time.Now()), incomingObjects, incomingBytes)
	return err
}
