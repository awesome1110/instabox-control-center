// Package appmanage provides local application backup policy and catalog helpers.
// Automatic snapshots contain only the SQLite application database; credentials
// and SSH private keys remain in their separate protected stores.
package appmanage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	PolicyFilename = "database-backup-policy.json"
	MinIntervalHrs = 1
	MaxIntervalHrs = 168
	MinRetention   = 1
	MaxRetention   = 30
	RetryDelay     = time.Hour
)

type Policy struct {
	Enabled       bool      `json:"enabled"`
	IntervalHours int       `json:"intervalHours"`
	Retention     int       `json:"retention"`
	LastSuccessAt time.Time `json:"lastSuccessAt,omitempty"`
	NextRunAt     time.Time `json:"nextRunAt,omitempty"`
	LastError     string    `json:"lastError,omitempty"`
}

func DefaultPolicy() Policy {
	return Policy{IntervalHours: 24, Retention: 7}
}

func (p Policy) Validate() error {
	if p.IntervalHours < MinIntervalHrs || p.IntervalHours > MaxIntervalHrs {
		return fmt.Errorf("automatic backup interval must be between %d and %d hours", MinIntervalHrs, MaxIntervalHrs)
	}
	if p.Retention < MinRetention || p.Retention > MaxRetention {
		return fmt.Errorf("automatic backup retention must be between %d and %d snapshots", MinRetention, MaxRetention)
	}
	if !p.Enabled && !p.NextRunAt.IsZero() {
		return fmt.Errorf("disabled automatic backups cannot have a scheduled next run")
	}
	if p.Enabled && p.NextRunAt.IsZero() {
		return fmt.Errorf("enabled automatic backups must have a scheduled next run")
	}
	if len(p.LastError) > 1024 || strings.ContainsAny(p.LastError, "\x00\r\n") {
		return fmt.Errorf("backup status message is invalid")
	}
	return nil
}

func LoadPolicy(dir string) (Policy, error) {
	p := DefaultPolicy()
	path := filepath.Join(dir, PolicyFilename)
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	if err != nil {
		return p, err
	}
	if len(data) > 64<<10 {
		return p, fmt.Errorf("backup policy file is too large")
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return DefaultPolicy(), fmt.Errorf("backup policy file is invalid: %w", err)
	}
	if p.IntervalHours == 0 {
		p.IntervalHours = 24
	}
	if p.Retention == 0 {
		p.Retention = 7
	}
	if err := p.Validate(); err != nil {
		return DefaultPolicy(), err
	}
	return p, nil
}

func SavePolicy(dir string, p Policy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".backup-policy-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(append(data, '\n'))
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmpName, filepath.Join(dir, PolicyFilename)); err != nil {
		return err
	}
	ok = true
	return nil
}

func Configure(p Policy, enabled bool, intervalHours, retention int, now time.Time) (Policy, error) {
	wasEnabled, oldInterval, oldNext := p.Enabled, p.IntervalHours, p.NextRunAt
	p.Enabled = enabled
	p.IntervalHours = intervalHours
	p.Retention = retention
	p.LastError = ""
	if enabled {
		if !wasEnabled || oldInterval != intervalHours || oldNext.IsZero() {
			p.NextRunAt = now.UTC().Add(time.Duration(intervalHours) * time.Hour)
		} else {
			// Retention-only changes must not postpone an already scheduled backup.
			p.NextRunAt = oldNext
		}
	} else {
		p.NextRunAt = time.Time{}
	}
	return p, p.Validate()
}

func Due(p Policy, now time.Time) bool {
	return p.Enabled && !p.NextRunAt.IsZero() && !now.Before(p.NextRunAt)
}

func RecordSuccess(p Policy, now time.Time) Policy {
	p.LastSuccessAt = now.UTC()
	p.LastError = ""
	if p.Enabled {
		p.NextRunAt = now.UTC().Add(time.Duration(p.IntervalHours) * time.Hour)
	} else {
		p.NextRunAt = time.Time{}
	}
	return p
}

func RecordFailure(p Policy, now time.Time, err error) Policy {
	if err != nil {
		p.LastError = strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(err.Error())
		if len(p.LastError) > 1024 {
			p.LastError = p.LastError[:1024]
		}
	}
	if p.Enabled {
		p.NextRunAt = now.UTC().Add(RetryDelay)
	} else {
		p.NextRunAt = time.Time{}
	}
	return p
}

type BackupItem struct {
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Kind      string    `json:"kind"`
	SizeBytes int64     `json:"sizeBytes"`
	Modified  time.Time `json:"modified"`
}

func managedDatabaseBackup(name string) (string, bool) {
	lower := strings.ToLower(name)
	if !strings.HasSuffix(lower, ".sqlite3") && !strings.HasSuffix(lower, ".db") {
		return "", false
	}
	switch {
	case strings.HasPrefix(lower, "auto-backup-"):
		return "Automatic", true
	case strings.HasPrefix(lower, "backup-"):
		return "Manual database", true
	case strings.HasPrefix(lower, "pre-restore-"):
		return "Restore safety", true
	case strings.HasPrefix(lower, "pre-migration-import-"):
		return "Migration safety", true
	default:
		return "", false
	}
}

// LatestRestorableBackup selects the newest user-created snapshot. Restore safety
// copies are intentionally excluded so a prior rollback copy is never selected by
// the default Restore newest action.
func LatestRestorableBackup(items []BackupItem) (BackupItem, bool) {
	var latest BackupItem
	found := false
	for _, item := range items {
		if item.Kind != "Automatic" && item.Kind != "Manual database" {
			continue
		}
		if !found || item.Modified.After(latest.Modified) {
			latest = item
			found = true
		}
	}
	return latest, found
}

func ListDatabaseBackups(dir string) ([]BackupItem, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []BackupItem{}, nil
	}
	if err != nil {
		return nil, err
	}
	items := make([]BackupItem, 0, len(entries))
	for _, entry := range entries {
		kind, managed := managedDatabaseBackup(entry.Name())
		if !managed || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		items = append(items, BackupItem{Name: entry.Name(), Path: filepath.Join(dir, entry.Name()), Kind: kind, SizeBytes: info.Size(), Modified: info.ModTime().UTC()})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Modified.After(items[j].Modified) })
	return items, nil
}

// CreateDatabaseBackup creates into a temporary file, verifies the completed
// database, then atomically promotes it to the final timestamped name.
func CreateDatabaseBackup(dir string, now time.Time, create func(string) error, verify func(string) error) (BackupItem, error) {
	if create == nil || verify == nil {
		return BackupItem{}, fmt.Errorf("backup create and verification functions are required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return BackupItem{}, err
	}
	tmp, err := os.CreateTemp(dir, ".auto-backup-*.tmp.sqlite3")
	if err != nil {
		return BackupItem{}, err
	}
	tmpPath := tmp.Name()
	if err = tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return BackupItem{}, err
	}
	defer os.Remove(tmpPath)
	if err = create(tmpPath); err != nil {
		return BackupItem{}, fmt.Errorf("create database snapshot: %w", err)
	}
	if err = verify(tmpPath); err != nil {
		return BackupItem{}, fmt.Errorf("snapshot integrity verification failed: %w", err)
	}
	stamp := now.UTC().Format("20060102-150405")
	randomSuffix := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(tmpPath), ".auto-backup-"), ".tmp.sqlite3")
	finalPath := filepath.Join(dir, "auto-backup-"+stamp+"-"+randomSuffix+".sqlite3")
	if err = os.Chmod(tmpPath, 0600); err != nil {
		return BackupItem{}, err
	}
	if err = os.Rename(tmpPath, finalPath); err != nil {
		return BackupItem{}, err
	}
	info, err := os.Stat(finalPath)
	if err != nil {
		return BackupItem{}, err
	}
	return BackupItem{Name: filepath.Base(finalPath), Path: finalPath, Kind: "Automatic", SizeBytes: info.Size(), Modified: info.ModTime().UTC()}, nil
}

// PruneAutomaticBackups only removes app-managed auto-backup files. Manual and
// pre-restore safety snapshots are never deleted by retention cleanup.
func PruneAutomaticBackups(dir string, retention int) ([]string, error) {
	if retention < MinRetention || retention > MaxRetention {
		return nil, fmt.Errorf("retention must be between %d and %d snapshots", MinRetention, MaxRetention)
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	type candidate struct {
		path string
		mod  time.Time
	}
	var files []candidate
	for _, entry := range entries {
		if !strings.HasPrefix(strings.ToLower(entry.Name()), "auto-backup-") || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".sqlite3") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, candidate{path: filepath.Join(dir, entry.Name()), mod: info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	var removed []string
	if len(files) <= retention {
		return removed, nil
	}
	for _, file := range files[retention:] {
		if err := os.Remove(file.path); err != nil {
			return removed, fmt.Errorf("remove expired automatic backup %q: %w", filepath.Base(file.path), err)
		}
		removed = append(removed, file.path)
	}
	return removed, nil
}

// CleanupTemporaryBackups removes only incomplete hidden temp files left by
// an interrupted previous process. The application holds a single-instance
// data-directory lock before calling this during startup.
func CleanupTemporaryBackups(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var removed []string
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if !strings.HasPrefix(name, ".auto-backup-") || !strings.HasSuffix(name, ".tmp.sqlite3") || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := os.Remove(path); err != nil {
			return removed, fmt.Errorf("remove interrupted temporary backup %q: %w", entry.Name(), err)
		}
		removed = append(removed, path)
	}
	return removed, nil
}

// SQLiteHeaderValid is a cheap preflight check. Call the platform SQLite
// integrity verifier as well before restoring or declaring a backup healthy.
func SQLiteHeaderValid(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() < 100 {
		return fmt.Errorf("database snapshot is not a regular SQLite database file")
	}
	header := make([]byte, 16)
	if _, err := io.ReadFull(f, header); err != nil {
		return err
	}
	if string(header) != "SQLite format 3\x00" {
		return fmt.Errorf("database snapshot has an invalid SQLite header")
	}
	return nil
}
