package appmanage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPolicyDefaultsAndValidation(t *testing.T) {
	p := DefaultPolicy()
	if p.Enabled || p.IntervalHours != 24 || p.Retention != 7 {
		t.Fatalf("unexpected defaults: %+v", p)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	p.Retention = 0
	if err := p.Validate(); err == nil {
		t.Fatal("invalid retention accepted")
	}
}

func TestPolicySaveLoadAndAtomicReplacement(t *testing.T) {
	dir := t.TempDir()
	p := DefaultPolicy()
	p, err := Configure(p, true, 12, 14, time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if err := SavePolicy(dir, p); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPolicy(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Enabled != p.Enabled || got.IntervalHours != 12 || got.Retention != 14 || !got.NextRunAt.Equal(p.NextRunAt) {
		t.Fatalf("policy round-trip mismatch: got %+v want %+v", got, p)
	}
	p.Retention = 0
	if err := SavePolicy(dir, p); err == nil {
		t.Fatal("invalid policy saved")
	}
	got, err = LoadPolicy(dir)
	if err != nil || got.Retention != 14 {
		t.Fatalf("failed update damaged last valid policy: %+v err=%v", got, err)
	}
}

func TestDueAndRetryScheduling(t *testing.T) {
	now := time.Now().UTC()
	p, err := Configure(DefaultPolicy(), true, 6, 7, now)
	if err != nil {
		t.Fatal(err)
	}
	if Due(p, now.Add(5*time.Hour+59*time.Minute)) || !Due(p, now.Add(6*time.Hour)) {
		t.Fatal("due boundary is incorrect")
	}
	originalNext := p.NextRunAt
	retentionOnly, err := Configure(p, true, 6, 14, now.Add(2*time.Hour))
	if err != nil || !retentionOnly.NextRunAt.Equal(originalNext) {
		t.Fatalf("retention-only change should preserve schedule: %+v err=%v", retentionOnly, err)
	}
	intervalChanged, err := Configure(retentionOnly, true, 12, 14, now.Add(2*time.Hour))
	if err != nil || !intervalChanged.NextRunAt.Equal(now.Add(14*time.Hour)) {
		t.Fatalf("interval change should recalculate next run: %+v err=%v", intervalChanged, err)
	}
	p = RecordFailure(p, now.Add(6*time.Hour), errors.New("disk full"))
	if !p.NextRunAt.Equal(now.Add(7*time.Hour)) || p.LastError != "disk full" {
		t.Fatalf("unexpected retry state: %+v", p)
	}
	p = RecordSuccess(p, now.Add(7*time.Hour))
	if p.LastError != "" || !p.NextRunAt.Equal(now.Add(13*time.Hour)) {
		t.Fatalf("unexpected success state: %+v", p)
	}
	p, _ = Configure(p, false, 6, 7, now)
	if Due(p, now.Add(24*time.Hour)) || !p.NextRunAt.IsZero() {
		t.Fatal("disabled policy still schedules work")
	}
}

func TestCreateBackupVerifiesBeforePromotion(t *testing.T) {
	dir := t.TempDir()
	create := func(path string) error { return os.WriteFile(path, []byte("valid snapshot"), 0600) }
	verify := func(path string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if string(b) != "valid snapshot" {
			return errors.New("bad snapshot")
		}
		return nil
	}
	item, err := CreateDatabaseBackup(dir, time.Date(2026, 12, 14, 12, 30, 0, 0, time.UTC), create, verify)
	if err != nil {
		t.Fatal(err)
	}
	if item.Kind != "Automatic" || item.SizeBytes == 0 {
		t.Fatalf("unexpected item: %+v", item)
	}
	items, err := ListDatabaseBackups(dir)
	if err != nil || len(items) != 1 || items[0].Name != item.Name {
		t.Fatalf("catalog mismatch: %+v err=%v", items, err)
	}
	if _, err := CreateDatabaseBackup(dir, time.Now(), create, func(string) error { return errors.New("corrupt") }); err == nil {
		t.Fatal("unverified backup was promoted")
	}
	items, err = ListDatabaseBackups(dir)
	if err != nil || len(items) != 1 {
		t.Fatalf("failed verification left a catalog entry: %+v err=%v", items, err)
	}
}

func TestRetentionOnlyPrunesAutomaticSnapshots(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		path := filepath.Join(dir, "auto-backup-"+base.Add(time.Duration(i)*time.Hour).Format("20060102-150405")+".sqlite3")
		if err := os.WriteFile(path, []byte("snapshot"), 0600); err != nil {
			t.Fatal(err)
		}
		stamp := base.Add(time.Duration(i) * time.Hour)
		_ = os.Chtimes(path, stamp, stamp)
	}
	manual := filepath.Join(dir, "backup-manual.sqlite3")
	if err := os.WriteFile(manual, []byte("manual"), 0600); err != nil {
		t.Fatal(err)
	}
	removed, err := PruneAutomaticBackups(dir, 2)
	if err != nil || len(removed) != 2 {
		t.Fatalf("removed=%v err=%v", removed, err)
	}
	items, err := ListDatabaseBackups(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("expected two automatic and one manual snapshot, got %d", len(items))
	}
	foundManual := false
	for _, item := range items {
		if item.Name == filepath.Base(manual) {
			foundManual = true
		}
	}
	if !foundManual {
		t.Fatal("retention removed manual backup")
	}
}

func TestSQLiteHeaderValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ok.sqlite3")
	valid := append([]byte("SQLite format 3\x00"), make([]byte, 100)...)
	if err := os.WriteFile(path, valid, 0600); err != nil {
		t.Fatal(err)
	}
	if err := SQLiteHeaderValid(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a database"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SQLiteHeaderValid(path); err == nil {
		t.Fatal("invalid SQLite header accepted")
	}
}

func TestRetentionDoesNotPanicWhenBelowLimit(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		path := filepath.Join(dir, "auto-backup-"+time.Now().Add(time.Duration(i)*time.Second).Format("20060102-150405")+".sqlite3")
		if err := os.WriteFile(path, []byte("snapshot"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := PruneAutomaticBackups(dir, 7)
	if err != nil || len(removed) != 0 {
		t.Fatalf("unexpected prune result: %v err=%v", removed, err)
	}
}

func TestLatestRestorableBackupSkipsSafetyCopies(t *testing.T) {
	items := []BackupItem{
		{Name: "pre-restore-new.sqlite3", Kind: "Restore safety", Modified: time.Unix(30, 0)},
		{Name: "auto-backup-new.sqlite3", Kind: "Automatic", Modified: time.Unix(20, 0)},
		{Name: "pre-migration.sqlite3", Kind: "Migration safety", Modified: time.Unix(40, 0)},
		{Name: "backup-old.sqlite3", Kind: "Manual database", Modified: time.Unix(10, 0)},
	}
	item, ok := LatestRestorableBackup(items)
	if !ok || item.Name != "auto-backup-new.sqlite3" {
		t.Fatalf("wrong default restore target: %+v ok=%t", item, ok)
	}
	if _, ok := LatestRestorableBackup([]BackupItem{{Kind: "Restore safety"}}); ok {
		t.Fatal("safety copy should not be a default restore target")
	}
}

func TestCleanupTemporaryBackupsOnlyRemovesIncompleteTempFiles(t *testing.T) {
	dir := t.TempDir()
	temp := filepath.Join(dir, ".auto-backup-abcd.tmp.sqlite3")
	complete := filepath.Join(dir, "auto-backup-20261214-120000-abcd.sqlite3")
	manual := filepath.Join(dir, "backup-manual.sqlite3")
	for _, path := range []string{temp, complete, manual} {
		if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := CleanupTemporaryBackups(dir)
	if err != nil || len(removed) != 1 || removed[0] != temp {
		t.Fatalf("removed=%v err=%v", removed, err)
	}
	for _, path := range []string{complete, manual} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("cleanup removed completed/manual backup %s: %v", path, err)
		}
	}
}
