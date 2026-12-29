package portable

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/core"
)

const (
	Format        = "instabox-control-center-portable-backup"
	Schema        = 1
	MinPassphrase = 12
	iterations    = 600_000
	maxPlaintext  = 128 << 20
	maxFileSize   = 160 << 20
)

var magic = []byte{'I', 'B', 'C', 'C', 'B', 'K', '0', '1'}

type UISettings struct {
	Scale                       float64 `json:"scale"`
	NotificationsEnabled        bool    `json:"notificationsEnabled"`
	StartupEnabled              bool    `json:"startupEnabled,omitempty"`
	StartMinimized              bool    `json:"startMinimized,omitempty"`
	AutomaticDatabaseBackups    bool    `json:"automaticDatabaseBackups,omitempty"`
	DatabaseBackupIntervalHours int     `json:"databaseBackupIntervalHours,omitempty"`
	DatabaseBackupRetention     int     `json:"databaseBackupRetention,omitempty"`
}

type Bundle struct {
	Format     string                `json:"format"`
	Schema     int                   `json:"schema"`
	AppVersion string                `json:"appVersion"`
	CreatedAt  time.Time             `json:"createdAt"`
	Snapshot   core.PortableSnapshot `json:"snapshot"`
	UI         UISettings            `json:"ui"`
}

type Summary struct {
	AppVersion       string
	Schema           int
	CreatedAt        time.Time
	AccountCount     int
	MachineCount     int
	SSHIdentityCount int
	ScheduleCount    int
	OperationCount   int
	SizeBytes        int64
}

func Summarize(bundle Bundle, size int64) Summary {
	return Summary{AppVersion: bundle.AppVersion, Schema: bundle.Schema, CreatedAt: bundle.CreatedAt, AccountCount: len(bundle.Snapshot.State.Accounts), MachineCount: len(bundle.Snapshot.State.Machines), SSHIdentityCount: len(bundle.Snapshot.SSHKeys), ScheduleCount: len(bundle.Snapshot.State.Tasks), OperationCount: len(bundle.Snapshot.State.Operations), SizeBytes: size}
}

// InspectFile authenticates, decrypts, schema-checks and validates a migration backup without changing local state.
func InspectFile(path, passphrase string) (Bundle, Summary, error) {
	bundle, err := ReadFile(path, passphrase)
	if err != nil {
		return Bundle{}, Summary{}, err
	}
	if err = ValidateBundle(bundle); err != nil {
		return Bundle{}, Summary{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Bundle{}, Summary{}, err
	}
	return bundle, Summarize(bundle, info.Size()), nil
}

func ValidateBundle(bundle Bundle) error {
	if bundle.Format != Format || bundle.Schema != Schema {
		return fmt.Errorf("unsupported backup format or schema")
	}
	if strings.TrimSpace(bundle.AppVersion) == "" {
		return fmt.Errorf("backup application version is missing")
	}
	if bundle.CreatedAt.IsZero() {
		return fmt.Errorf("backup timestamp is missing")
	}
	if bundle.UI.Scale < 0.75 || bundle.UI.Scale > 1.75 {
		return fmt.Errorf("backup contains an invalid UI scale")
	}
	if bundle.UI.StartMinimized && !bundle.UI.StartupEnabled {
		return fmt.Errorf("backup requests minimized startup while Windows startup is disabled")
	}
	if bundle.UI.DatabaseBackupIntervalHours != 0 && (bundle.UI.DatabaseBackupIntervalHours < 1 || bundle.UI.DatabaseBackupIntervalHours > 168) {
		return fmt.Errorf("backup contains an invalid automatic database backup interval")
	}
	if bundle.UI.DatabaseBackupRetention != 0 && (bundle.UI.DatabaseBackupRetention < 1 || bundle.UI.DatabaseBackupRetention > 30) {
		return fmt.Errorf("backup contains an invalid automatic database backup retention")
	}
	if bundle.UI.AutomaticDatabaseBackups && (bundle.UI.DatabaseBackupIntervalHours == 0 || bundle.UI.DatabaseBackupRetention == 0) {
		return fmt.Errorf("backup enables automatic database backups without a valid interval and retention")
	}
	return core.ValidatePortableSnapshot(bundle.Snapshot)
}

// WriteFile serializes and compresses the complete migration bundle, then encrypts
// it with AES-256-GCM. PBKDF2-HMAC-SHA256 derives the key from the user's passphrase.
func WriteFile(path string, bundle Bundle, passphrase string) error {
	if err := ValidatePassphrase(passphrase); err != nil {
		return err
	}
	if bundle.Format == "" {
		bundle.Format = Format
	}
	if bundle.Schema == 0 {
		bundle.Schema = Schema
	}
	if bundle.CreatedAt.IsZero() {
		bundle.CreatedAt = time.Now().UTC()
	}
	if err := ValidateBundle(bundle); err != nil {
		return fmt.Errorf("backup export validation failed: %w", err)
	}
	plain, err := json.Marshal(bundle)
	if err != nil {
		return fmt.Errorf("serialize backup: %w", err)
	}
	if len(plain) > maxPlaintext {
		return fmt.Errorf("backup data exceeds the %d MiB safety limit", maxPlaintext>>20)
	}
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	if _, err = zw.Write(plain); err == nil {
		err = zw.Close()
	} else {
		_ = zw.Close()
	}
	if err != nil {
		return fmt.Errorf("compress backup: %w", err)
	}

	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	if _, err = rand.Read(salt); err != nil {
		return err
	}
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	key := pbkdf2SHA256([]byte(passphrase), salt, iterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return err
	}
	header := make([]byte, 0, len(magic)+len(salt)+len(nonce))
	header = append(header, magic...)
	header = append(header, salt...)
	header = append(header, nonce...)
	ciphertext := gcm.Seal(nil, nonce, compressed.Bytes(), header)
	payload := append(header, ciphertext...)

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".instabox-backup-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(payload)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// Authenticate the temporary file before touching the last known-good destination.
	verified, err := ReadFile(tmpName, passphrase)
	if err != nil {
		return fmt.Errorf("new backup failed verification; existing backup was left untouched: %w", err)
	}
	if err = ValidateBundle(verified); err != nil {
		return fmt.Errorf("new backup contents failed validation; existing backup was left untouched: %w", err)
	}
	want, _ := json.Marshal(bundle)
	got, _ := json.Marshal(verified)
	if !bytes.Equal(want, got) {
		return fmt.Errorf("new backup verification did not match the exported snapshot; existing backup was left untouched")
	}

	// Windows does not consistently replace an existing destination with os.Rename.
	// Keep the old destination until the promoted file has been authenticated again.
	backupPath := path + ".previous"
	_, statErr := os.Stat(path)
	hadPrevious := statErr == nil
	if statErr != nil && !os.IsNotExist(statErr) {
		return statErr
	}
	if hadPrevious {
		_ = os.Remove(backupPath)
		if err = os.Rename(path, backupPath); err != nil {
			return fmt.Errorf("could not preserve the existing backup file: %w", err)
		}
	}
	if err = os.Rename(tmpName, path); err != nil {
		if hadPrevious {
			_ = os.Rename(backupPath, path)
		}
		return err
	}
	// Reopen the promoted path before deleting the last known-good backup.
	if _, err = ReadFile(path, passphrase); err != nil {
		_ = os.Remove(path)
		if hadPrevious {
			_ = os.Rename(backupPath, path)
		}
		return fmt.Errorf("promoted backup failed verification; previous backup restored: %w", err)
	}
	if hadPrevious {
		_ = os.Remove(backupPath)
	}
	ok = true

	return nil
}

func ReadFile(path, passphrase string) (Bundle, error) {
	var bundle Bundle
	if len([]rune(passphrase)) < MinPassphrase {
		return bundle, fmt.Errorf("enter the backup passphrase (at least %d characters)", MinPassphrase)
	}
	f, err := os.Open(path)
	if err != nil {
		return bundle, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return bundle, err
	}
	if info.Size() < int64(len(magic)+16+12+16) || info.Size() > maxFileSize {
		return bundle, fmt.Errorf("backup file has an invalid size")
	}
	payload, err := io.ReadAll(io.LimitReader(f, maxFileSize+1))
	if err != nil {
		return bundle, err
	}
	headerLen := len(magic) + 16 + 12
	if len(payload) < headerLen+16 || !bytes.Equal(payload[:len(magic)], magic) {
		return bundle, fmt.Errorf("this is not a supported InstaBox encrypted backup file")
	}
	salt := payload[len(magic) : len(magic)+16]
	nonce := payload[len(magic)+16 : headerLen]
	header := payload[:headerLen]
	key := pbkdf2SHA256([]byte(passphrase), salt, iterations, 32)
	block, err := aes.NewCipher(key)
	if err != nil {
		return bundle, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return bundle, err
	}
	compressed, err := gcm.Open(nil, nonce, payload[headerLen:], header)
	if err != nil {
		return bundle, errors.New("backup could not be decrypted: wrong passphrase or damaged file")
	}
	zr, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return bundle, fmt.Errorf("backup compression data is invalid: %w", err)
	}
	plain, err := io.ReadAll(io.LimitReader(zr, maxPlaintext+1))
	closeErr := zr.Close()
	if err != nil {
		return bundle, err
	}
	if closeErr != nil {
		return bundle, closeErr
	}
	if len(plain) > maxPlaintext {
		return bundle, fmt.Errorf("decrypted backup exceeds the %d MiB safety limit", maxPlaintext>>20)
	}
	if err := json.Unmarshal(plain, &bundle); err != nil {
		return bundle, fmt.Errorf("backup contents are invalid: %w", err)
	}
	if err := ValidateBundle(bundle); err != nil {
		return Bundle{}, err
	}
	return bundle, nil
}

// PBKDF2-HMAC-SHA256; implemented locally to keep the Windows build dependency-free.
func pbkdf2SHA256(password, salt []byte, rounds, keyLen int) []byte {
	hLen := sha256.Size
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	var counter [4]byte
	mac := hmac.New(sha256.New, password)
	for block := 1; block <= blocks; block++ {
		binary.BigEndian.PutUint32(counter[:], uint32(block))
		mac.Reset()
		_, _ = mac.Write(salt)
		_, _ = mac.Write(counter[:])
		u := mac.Sum(nil)
		t := append([]byte(nil), u...)
		for i := 1; i < rounds; i++ {
			mac.Reset()
			_, _ = mac.Write(u)
			u = mac.Sum(nil)
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

// ValidatePassphrase is shared by the UI and tests; never logs or returns the secret.
func ValidatePassphrase(passphrase string) error {
	if len([]rune(strings.TrimSpace(passphrase))) < MinPassphrase {
		return fmt.Errorf("passphrase must contain at least %d non-space characters", MinPassphrase)
	}
	return nil
}
