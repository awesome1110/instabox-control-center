package portable

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/core"
)

func fixture() Bundle {
	key := "secret-api-key"
	h := sha256.Sum256([]byte(key))
	accountID := "acct-" + hex.EncodeToString(h[:12])
	return Bundle{
		Format: Format, Schema: Schema, AppVersion: "0.9.1", CreatedAt: time.Now().UTC(),
		Snapshot: core.PortableSnapshot{
			State:       core.State{Poll: 15, Light: true, Intelligence: core.DefaultIntelligenceSettings(), Accounts: []core.Account{{ID: accountID, Name: "Production"}}},
			Credentials: map[string]string{accountID: key},
			SSHKeys:     map[string]core.SSHKeyMaterial{accountID: {Private: []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nfixture\n-----END OPENSSH PRIVATE KEY-----"), Public: []byte("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFixtureKey")}},
		},
		UI: UISettings{Scale: 1.25, NotificationsEnabled: true, StartupEnabled: true, StartMinimized: true, AutomaticDatabaseBackups: true, DatabaseBackupIntervalHours: 12, DatabaseBackupRetention: 14},
	}
}

func TestEncryptedBackupRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.ibccbackup")
	want := fixture()
	if err := WriteFile(path, want, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(path, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte("secret-api-key"))
	accountID := "acct-" + hex.EncodeToString(hash[:12])
	if got.Format != Format || got.Schema != Schema || got.Snapshot.Credentials[accountID] != "secret-api-key" || !bytes.Contains(got.Snapshot.SSHKeys[accountID].Private, []byte("BEGIN OPENSSH PRIVATE KEY")) || got.UI.Scale != 1.25 || !got.UI.StartupEnabled || !got.UI.StartMinimized || !got.UI.AutomaticDatabaseBackups || got.UI.DatabaseBackupIntervalHours != 12 || got.UI.DatabaseBackupRetention != 14 {
		t.Fatalf("round-trip lost backup data: %+v", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() < 52 {
		t.Fatalf("encrypted backup is unexpectedly small: %d", info.Size())
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(contents, []byte("secret-api-key")) || bytes.Contains(contents, []byte("private-key")) {
		t.Fatal("backup leaked credentials or SSH private material in plaintext")
	}
}

func TestEncryptedBackupRejectsWrongPassphraseAndTampering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.ibccbackup")
	if err := WriteFile(path, fixture(), "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(path, "incorrect horse battery staple"); err == nil {
		t.Fatal("wrong passphrase accepted")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	b[len(b)-1] ^= 0xff
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(path, "correct horse battery staple"); err == nil {
		t.Fatal("tampered backup accepted")
	}
}

func TestEncryptedBackupRejectsShortPassphrase(t *testing.T) {
	if err := ValidatePassphrase("short"); err == nil {
		t.Fatal("short passphrase accepted")
	}
	if err := WriteFile(filepath.Join(t.TempDir(), "x.ibccbackup"), fixture(), "short"); err == nil {
		t.Fatal("short passphrase exported")
	}
}

func TestEncryptedBackupCanSafelyOverwriteExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.ibccbackup")
	if err := WriteFile(path, fixture(), "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	second := fixture()
	second.UI.Scale = 1.5
	if err := WriteFile(path, second, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(path, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if got.UI.Scale != 1.5 {
		t.Fatalf("overwrite did not replace backup: scale=%v", got.UI.Scale)
	}
	if _, err := os.Stat(path + ".previous"); !os.IsNotExist(err) {
		t.Fatalf("temporary previous file was not cleaned up: %v", err)
	}
}

func TestEncryptedBackupRejectsMinimizedStartupWithoutStartupEnabled(t *testing.T) {
	bundle := fixture()
	bundle.UI.StartupEnabled = false
	bundle.UI.StartMinimized = true
	path := filepath.Join(t.TempDir(), "invalid-startup.ibccbackup")
	if err := WriteFile(path, bundle, "correct horse battery staple"); err == nil {
		t.Fatal("backup with minimized startup while Windows startup is disabled was written")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("invalid backup file should not be created: %v", err)
	}
}

func TestFailedExportPreservesLastKnownGoodBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.ibccbackup")
	want := fixture()
	if err := WriteFile(path, want, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	invalid := fixture()
	invalid.UI.StartupEnabled = false
	if err := WriteFile(path, invalid, "correct horse battery staple"); err == nil {
		t.Fatal("invalid replacement backup was accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("failed export replaced the last known-good backup")
	}
	if _, _, err := InspectFile(path, "correct horse battery staple"); err != nil {
		t.Fatalf("last known-good backup no longer verifies: %v", err)
	}
}

func TestInspectFileReturnsVerifiedBackupSummary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "migration.ibccbackup")
	if err := WriteFile(path, fixture(), "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	_, summary, err := InspectFile(path, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if summary.AppVersion != "0.9.1" || summary.Schema != Schema || summary.AccountCount != 1 || summary.SSHIdentityCount != 1 || summary.MachineCount != 0 || summary.SizeBytes <= 0 || summary.CreatedAt.IsZero() {
		t.Fatalf("unexpected verified backup summary: %+v", summary)
	}
}

func TestEncryptedBackupPreservesOrganizationAutomationAndUpdateSettings(t *testing.T) {
	bundle := fixture()
	accountID := bundle.Snapshot.State.Accounts[0].ID
	group := core.Group{ID: "group-prod", Name: "Production", Color: "indigo", CreatedAt: time.Now().UTC()}
	bundle.Snapshot.State.Groups = []core.Group{group}
	bundle.Snapshot.State.Machines = []core.Machine{{ID: accountID + "/m1", ProviderID: "m1", Account: accountID, Name: "api-prod", State: "RUNNING", GroupID: group.ID, Tags: []string{"critical", "api"}, Favorite: true}}
	bundle.Snapshot.State.SavedViews = []core.SavedView{{ID: "view-critical", Name: "Critical", AccountID: accountID, GroupID: group.ID, Tag: "critical", FavoritesOnly: true, StateFilter: "RUNNING"}}
	bundle.Snapshot.State.AutomationPaused = true
	bundle.Snapshot.State.Intelligence = core.IntelligenceSettings{ResourceAlertsEnabled: false, CPUWarningPct: 80, MemoryWarningPct: 88}
	bundle.Snapshot.State.Notifications = core.DefaultNotificationRules()
	bundle.Snapshot.State.Notifications.QuietHoursEnabled = true
	bundle.Snapshot.State.UpdateManifestURL = "https://updates.example.test/stable.json"
	path := filepath.Join(t.TempDir(), "complete.ibccbackup")
	if err := WriteFile(path, bundle, "correct horse battery staple"); err != nil {
		t.Fatal(err)
	}
	got, err := ReadFile(path, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	s := got.Snapshot.State
	if len(s.Groups) != 1 || len(s.SavedViews) != 1 || len(s.Machines) != 1 || !s.Machines[0].Favorite || !s.AutomationPaused || !s.Notifications.QuietHoursEnabled || s.UpdateManifestURL != "https://updates.example.test/stable.json" || s.Intelligence.ResourceAlertsEnabled || s.Intelligence.CPUWarningPct != 80 || s.Intelligence.MemoryWarningPct != 88 {
		t.Fatalf("migration backup lost product settings: %+v", s)
	}
}

func TestMigrationBackupRejectsInvalidAutomaticBackupPolicy(t *testing.T) {
	bundle := fixture()
	bundle.UI.AutomaticDatabaseBackups = true
	bundle.UI.DatabaseBackupIntervalHours = 0
	bundle.UI.DatabaseBackupRetention = 7
	if err := ValidateBundle(bundle); err == nil {
		t.Fatal("enabled automatic backup policy without interval was accepted")
	}
	bundle.UI.AutomaticDatabaseBackups = false
	bundle.UI.DatabaseBackupIntervalHours = 24
	bundle.UI.DatabaseBackupRetention = 31
	if err := ValidateBundle(bundle); err == nil {
		t.Fatal("invalid backup retention was accepted")
	}
}

func TestMigrationBackupWithoutNewPolicyFieldsRemainsCompatible(t *testing.T) {
	bundle := fixture()
	bundle.UI.AutomaticDatabaseBackups = false
	bundle.UI.DatabaseBackupIntervalHours = 0
	bundle.UI.DatabaseBackupRetention = 0
	if err := ValidateBundle(bundle); err != nil {
		t.Fatalf("legacy v1.8 backup fields should remain compatible: %v", err)
	}
}
