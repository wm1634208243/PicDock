package app

import (
	"testing"
	"time"

	"github.com/wm1634208243/PicDock/internal/storage"
)

func TestMonthStartUTC(t *testing.T) {
	got := monthStartUTC(time.Date(2026, 12, 22, 23, 4, 5, 6, time.FixedZone("test", 8*3600)))
	want := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("monthStartUTC()=%s want=%s", got, want)
	}
}

func TestQuotaExceeded(t *testing.T) {
	config := storage.Config{QuotaEnabled: true, MaxStorageBytes: 1000, MaxMonthlyUploadObjects: 10}
	usage := storageUsage{StoredBytes: 900, StoredObjects: 9, MonthlyBytes: 400, MonthlyObjects: 9}

	if err := quotaExceeded(storage.Config{}, usage, 500, 5); err != nil {
		t.Fatalf("disabled quota rejected upload: %v", err)
	}
	if err := quotaExceeded(config, usage, 99, 1); err != nil {
		t.Fatalf("allowed upload rejected: %v", err)
	}
	if err := quotaExceeded(config, usage, 101, 1); err == nil {
		t.Fatal("storage byte overage accepted")
	}
	if err := quotaExceeded(config, usage, 99, 2); err == nil {
		t.Fatal("monthly object overage accepted")
	}
	if err := quotaExceeded(config, storageUsage{StoredBytes: 900, MonthlyObjects: 10}, 1, 0); err != nil {
		t.Fatalf("zero-object check unexpectedly rejected: %v", err)
	}
	unlimitedUploads := storage.Config{QuotaEnabled: true, MaxStorageBytes: 1000}
	if err := quotaExceeded(unlimitedUploads, storageUsage{StoredBytes: 900, MonthlyObjects: 1_000_000}, 99, 2); err != nil {
		t.Fatalf("optional upload cap unexpectedly enforced: %v", err)
	}
}
