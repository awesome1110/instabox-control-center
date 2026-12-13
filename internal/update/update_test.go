package update

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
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
