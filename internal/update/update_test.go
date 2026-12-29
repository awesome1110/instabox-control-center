package update

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSignedManifestRoundTripAndTamper(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m := Manifest{Product: "InstaBox Control Center", Version: "1.0.0", Channel: "stable", OS: "windows", Arch: "amd64", URL: "https://downloads.example.test/InstaBoxControlCenter.exe", SHA256: strings.Repeat("a", 64), PublishedAt: time.Now().UTC()}
	payload, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := SignEnvelope(payload, priv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := VerifyEnvelope(envelope, pub)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "1.0.0" {
		t.Fatalf("version=%s", got.Version)
	}
	bad := strings.Replace(string(envelope), "1.0.0", "1.0.1", 1)
	if _, err := VerifyEnvelope([]byte(bad), pub); err == nil {
		t.Fatal("tampered payload accepted")
	}
}
func TestRejectHTTPAndNonWindowsManifest(t *testing.T) {
	m := Manifest{Product: "InstaBox Control Center", Version: "1.0.0", Channel: "stable", OS: "windows", Arch: "amd64", URL: "http://example.test/app.exe", SHA256: strings.Repeat("a", 64), PublishedAt: time.Now()}
	if ValidateManifest(m) == nil {
		t.Fatal("HTTP update URL accepted")
	}
	m.URL = "https://example.test/app.exe"
	m.Arch = "arm64"
	if ValidateManifest(m) == nil {
		t.Fatal("wrong architecture accepted")
	}
}

func TestManifestRejectsInvalidArtifactSize(t *testing.T) {
	m := Manifest{Product: "InstaBox Control Center", Version: "2.0.0", Channel: "stable", OS: "windows", Arch: "amd64", URL: "https://example.test/app.exe", SHA256: strings.Repeat("a", 64), PublishedAt: time.Now().UTC()}
	m.SizeBytes = -1
	if ValidateManifest(m) == nil {
		t.Fatal("negative artifact size accepted")
	}
	m.SizeBytes = MaxArtifactBytes + 1
	if ValidateManifest(m) == nil {
		t.Fatal("oversized artifact accepted")
	}
	m.SizeBytes = 1
	if err := ValidateManifest(m); err != nil {
		t.Fatalf("valid optional artifact size rejected: %v", err)
	}
}
func TestCompareVersions(t *testing.T) {
	if CompareVersions("1.0.0", "0.9.9") <= 0 || CompareVersions("1.0.0", "1.0.0") != 0 || CompareVersions("0.9.9", "1.0.0") >= 0 {
		t.Fatal("version comparison failed")
	}
}

func TestVerifyArtifactSHA256(t *testing.T) {
	path := t.TempDir() + "/release.exe"
	contents := []byte("windows-pe-test-fixture")
	if err := os.WriteFile(path, contents, 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(contents)
	if err := VerifyArtifact(path, hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if err := VerifyArtifact(path, strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong artifact hash accepted")
	}
}

func TestVerifyWindowsAMD64Artifact(t *testing.T) {
	fixture := filepath.Join("..", "..", "dist", "InstaBoxControlCenter_v1.9.0.exe")
	if _, err := os.Stat(fixture); err != nil {
		t.Skipf("release PE fixture unavailable: %v", err)
	}
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if err := VerifyWindowsAMD64Artifact(fixture, hex.EncodeToString(sum[:])); err != nil {
		t.Fatalf("valid Windows x64 executable rejected: %v", err)
	}
	if err := VerifyWindowsAMD64Artifact(fixture, strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong SHA-256 accepted")
	}
}

func TestDownloadArtifactStagesAndVerifiesWindowsPE(t *testing.T) {
	fixture := filepath.Join("..", "..", "dist", "InstaBoxControlCenter_v1.9.0.exe")
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Skipf("release PE fixture unavailable: %v", err)
	}
	sum := sha256.Sum256(data)
	wantHash := hex.EncodeToString(sum[:])
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", stringInt(len(data)))
		_, _ = w.Write(data)
	}))
	defer server.Close()

	destination := filepath.Join(t.TempDir(), "updates", "InstaBoxControlCenter_v2.0.0.exe")
	var lastProgress int64
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err = DownloadArtifact(ctx, server.Client(), server.URL+"/release.exe", destination, wantHash, int64(len(data)), func(downloaded, total int64) {
		lastProgress = downloaded
	})
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	if lastProgress != int64(len(data)) {
		t.Fatalf("progress=%d, want %d", lastProgress, len(data))
	}
	if err := VerifyWindowsAMD64Artifact(destination, wantHash); err != nil {
		t.Fatalf("staged artifact did not verify: %v", err)
	}
	// A second call must safely reuse the already verified staged artifact.
	if err := DownloadArtifact(ctx, server.Client(), server.URL+"/release.exe", destination, wantHash, int64(len(data)), nil); err != nil {
		t.Fatalf("verified staged artifact was not reused: %v", err)
	}
}

func TestDownloadArtifactRejectsHTTPAndHashMismatch(t *testing.T) {
	if err := DownloadArtifact(context.Background(), nil, "http://example.test/app.exe", filepath.Join(t.TempDir(), "app.exe"), strings.Repeat("a", 64), 0, nil); err == nil {
		t.Fatal("HTTP artifact URL accepted")
	}
	fixture := filepath.Join("..", "..", "dist", "InstaBoxControlCenter_v1.9.0.exe")
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Skipf("release PE fixture unavailable: %v", err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(data) }))
	defer server.Close()
	destination := filepath.Join(t.TempDir(), "app.exe")
	err = DownloadArtifact(context.Background(), server.Client(), server.URL, destination, strings.Repeat("0", 64), 0, nil)
	if err == nil {
		t.Fatal("artifact with incorrect hash accepted")
	}
	if _, statErr := os.Stat(destination); !os.IsNotExist(statErr) {
		t.Fatalf("unverified destination should not exist, stat error=%v", statErr)
	}
}

func TestDownloadArtifactRejectsHTTPSDowngradeRedirect(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not-an-executable"))
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL, http.StatusFound)
	}))
	defer secure.Close()
	destination := filepath.Join(t.TempDir(), "updates", "release.exe")
	err := DownloadArtifact(context.Background(), secure.Client(), secure.URL, destination, strings.Repeat("a", 64), 0, nil)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "non-https") {
		t.Fatalf("HTTPS downgrade redirect was not rejected: %v", err)
	}
	if _, statErr := os.Stat(destination); !os.IsNotExist(statErr) {
		t.Fatalf("redirect failure created a final artifact: %v", statErr)
	}
}

func stringInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func TestEmbeddedPinnedPublicKeyVerifiesFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/pinned-key-fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	key, err := PinnedPublicKey()
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := VerifyEnvelope(data, key)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Product != "InstaBox Control Center" || manifest.Version != "1.0.0" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
}
