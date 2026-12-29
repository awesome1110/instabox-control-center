package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"debug/pe"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

//go:embed update-ed25519-public.pem
var publicPEM []byte

var shaPattern = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)

// MaxArtifactBytes caps update downloads even when the signed manifest omits
// an explicit size. The current desktop application is much smaller than this.
const MaxArtifactBytes int64 = 128 << 20

type Manifest struct {
	Product     string    `json:"product"`
	Version     string    `json:"version"`
	Channel     string    `json:"channel"`
	OS          string    `json:"os"`
	Arch        string    `json:"arch"`
	URL         string    `json:"url"`
	SHA256      string    `json:"sha256"`
	SizeBytes   int64     `json:"sizeBytes,omitempty"`
	Notes       string    `json:"notes,omitempty"`
	PublishedAt time.Time `json:"publishedAt"`
}

type Envelope struct {
	Payload   json.RawMessage `json:"payload"`
	Signature string          `json:"signature"`
}

type Result struct {
	Manifest  Manifest
	Newer     bool
	CheckedAt time.Time
}

func PinnedPublicKey() (ed25519.PublicKey, error) {
	block, _ := pem.Decode(publicPEM)
	if block == nil {
		return nil, fmt.Errorf("embedded update public key is invalid")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("embedded update key is not Ed25519")
	}
	return key, nil
}

func VerifyEnvelope(data []byte, publicKey ed25519.PublicKey) (Manifest, error) {
	var env Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return Manifest{}, fmt.Errorf("invalid signed manifest envelope: %w", err)
	}
	if len(env.Payload) == 0 || len(env.Payload) > 64<<10 {
		return Manifest{}, fmt.Errorf("signed manifest payload is missing or too large")
	}
	sig, err := base64.StdEncoding.DecodeString(env.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return Manifest{}, fmt.Errorf("manifest signature encoding is invalid")
	}
	var canonical bytes.Buffer
	if err := json.Compact(&canonical, env.Payload); err != nil {
		return Manifest{}, fmt.Errorf("manifest payload is malformed")
	}
	if len(publicKey) != ed25519.PublicKeySize || !ed25519.Verify(publicKey, canonical.Bytes(), sig) {
		return Manifest{}, fmt.Errorf("manifest signature verification failed")
	}
	var m Manifest
	if err := json.Unmarshal(env.Payload, &m); err != nil {
		return Manifest{}, fmt.Errorf("manifest payload is invalid: %w", err)
	}
	if err := ValidateManifest(m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func ValidateManifest(m Manifest) error {
	if m.Product != "InstaBox Control Center" {
		return fmt.Errorf("manifest product does not match")
	}
	if _, ok := parseVersion(m.Version); !ok {
		return fmt.Errorf("manifest version is invalid")
	}
	if m.Channel != "stable" && m.Channel != "preview" {
		return fmt.Errorf("manifest channel must be stable or preview")
	}
	if m.OS != "windows" || m.Arch != "amd64" {
		return fmt.Errorf("manifest does not target Windows x64")
	}
	if !shaPattern.MatchString(m.SHA256) {
		return fmt.Errorf("manifest SHA-256 is invalid")
	}
	if m.SizeBytes < 0 || m.SizeBytes > MaxArtifactBytes {
		return fmt.Errorf("manifest artifact size is outside the permitted limit")
	}
	u, err := url.Parse(m.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("release URL must be an HTTPS URL without embedded credentials")
	}
	if m.PublishedAt.IsZero() {
		return fmt.Errorf("manifest publication time is missing")
	}
	if len(m.Notes) > 8192 {
		return fmt.Errorf("release notes are too large")
	}
	return nil
}

func Fetch(ctx context.Context, manifestURL, currentVersion string, client *http.Client) (Result, error) {
	var out Result
	u, err := url.Parse(strings.TrimSpace(manifestURL))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return out, fmt.Errorf("update manifest URL must use HTTPS")
	}
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing non-HTTPS update redirect")
			}
			if len(via) >= 3 {
				return fmt.Errorf("too many update redirects")
			}
			return nil
		}}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return out, fmt.Errorf("update manifest request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("update manifest returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
	if err != nil {
		return out, err
	}
	if len(data) > 64<<10 {
		return out, fmt.Errorf("update manifest exceeds 64 KiB")
	}
	key, err := PinnedPublicKey()
	if err != nil {
		return out, err
	}
	manifest, err := VerifyEnvelope(data, key)
	if err != nil {
		return out, err
	}
	out = Result{Manifest: manifest, Newer: CompareVersions(manifest.Version, currentVersion) > 0, CheckedAt: time.Now().UTC()}
	return out, nil
}

func VerifyArtifact(path, expectedSHA256 string) error {
	if !shaPattern.MatchString(expectedSHA256) {
		return fmt.Errorf("expected SHA-256 is invalid")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, expectedSHA256) {
		return fmt.Errorf("downloaded artifact SHA-256 does not match signed manifest")
	}
	return nil
}

// VerifyWindowsAMD64Artifact verifies both the signed-manifest hash and the
// executable format. Hash verification alone does not prove that a downloaded
// file is a runnable Windows x64 application.
func VerifyWindowsAMD64Artifact(path, expectedSHA256 string) error {
	if err := VerifyArtifact(path, expectedSHA256); err != nil {
		return err
	}
	f, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("downloaded artifact is not a valid Windows PE executable: %w", err)
	}
	defer f.Close()
	if f.FileHeader.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return fmt.Errorf("downloaded executable is not Windows x64 (AMD64)")
	}
	if _, ok := f.OptionalHeader.(*pe.OptionalHeader64); !ok {
		return fmt.Errorf("downloaded executable does not use the 64-bit Windows PE format")
	}
	return nil
}

// DownloadArtifact stages an update beside its final destination, verifies its
// SHA-256 and Windows x64 PE structure, then atomically promotes it. It never
// executes or replaces the running application. destination should be a
// versioned file inside the application's update-staging directory.
func DownloadArtifact(ctx context.Context, client *http.Client, artifactURL, destination, expectedSHA256 string, expectedSize int64, progress func(downloaded, total int64)) error {
	if !shaPattern.MatchString(expectedSHA256) {
		return fmt.Errorf("expected SHA-256 is invalid")
	}
	if expectedSize < 0 || expectedSize > MaxArtifactBytes {
		return fmt.Errorf("expected artifact size is outside the permitted limit")
	}
	u, err := url.Parse(strings.TrimSpace(artifactURL))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("update artifact URL must use HTTPS without embedded credentials")
	}
	if strings.TrimSpace(destination) == "" {
		return fmt.Errorf("update staging destination is empty")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		return fmt.Errorf("create update staging directory: %w", err)
	}
	// Reuse an already staged artifact only when it still passes both checks.
	if _, statErr := os.Stat(destination); statErr == nil {
		if err := VerifyWindowsAMD64Artifact(destination, expectedSHA256); err == nil {
			return nil
		}
		return fmt.Errorf("a file already exists at the staging destination but does not match this release; remove it or choose another staging name")
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Minute}
	}
	// Enforce HTTPS on every redirect, including when the caller supplies a
	// custom client (for example, a test client with a custom TLS root).
	clientCopy := *client
	originalRedirect := clientCopy.CheckRedirect
	clientCopy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("refusing non-HTTPS update redirect")
		}
		if len(via) >= 3 {
			return fmt.Errorf("too many update redirects")
		}
		if originalRedirect != nil {
			return originalRedirect(req, via)
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := clientCopy.Do(req)
	if err != nil {
		return fmt.Errorf("update artifact download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("update artifact returned HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > MaxArtifactBytes || (expectedSize > 0 && resp.ContentLength >= 0 && resp.ContentLength != expectedSize) {
		return fmt.Errorf("update artifact size does not match the permitted or signed size")
	}
	maxBytes := MaxArtifactBytes
	if expectedSize > 0 {
		maxBytes = expectedSize
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".instabox-update-*.part")
	if err != nil {
		return fmt.Errorf("create temporary update file: %w", err)
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		_ = tmp.Close()
		if !keep {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0600); err != nil {
		return err
	}
	h := sha256.New()
	reader := &downloadProgressReader{reader: io.LimitReader(resp.Body, maxBytes+1), total: resp.ContentLength, callback: progress}
	written, err := io.CopyBuffer(io.MultiWriter(tmp, h), reader, make([]byte, 128<<10))
	if err != nil {
		return fmt.Errorf("write staged update: %w", err)
	}
	if written > maxBytes {
		return fmt.Errorf("update artifact exceeds the %d-byte download limit", maxBytes)
	}
	if expectedSize > 0 && written != expectedSize {
		return fmt.Errorf("downloaded update size (%d bytes) does not match signed size (%d bytes)", written, expectedSize)
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, expectedSHA256) {
		return fmt.Errorf("downloaded artifact SHA-256 does not match signed manifest")
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("flush staged update: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := verifyWindowsAMD64PE(tmpPath); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, destination); err != nil {
		return fmt.Errorf("promote verified update into staging: %w", err)
	}
	keep = true
	return nil
}

type downloadProgressReader struct {
	reader   io.Reader
	total    int64
	read     int64
	lastSent int64
	callback func(downloaded, total int64)
}

func (r *downloadProgressReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	r.read += int64(n)
	if r.callback != nil && (r.read-r.lastSent >= 8<<20 || err == io.EOF) {
		r.lastSent = r.read
		r.callback(r.read, r.total)
	}
	return n, err
}

func verifyWindowsAMD64PE(path string) error {
	f, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("downloaded artifact is not a valid Windows PE executable: %w", err)
	}
	defer f.Close()
	if f.FileHeader.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return fmt.Errorf("downloaded executable is not Windows x64 (AMD64)")
	}
	if _, ok := f.OptionalHeader.(*pe.OptionalHeader64); !ok {
		return fmt.Errorf("downloaded executable does not use the 64-bit Windows PE format")
	}
	return nil
}

func CompareVersions(a, b string) int {
	pa, oka := parseVersion(a)
	pb, okb := parseVersion(b)
	if !oka || !okb {
		return 0
	}
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	if pa[3] == pb[3] {
		return 0
	}
	if pa[3] == 0 {
		return 1
	}
	if pb[3] == 0 {
		return -1
	}
	if pa[3] > pb[3] {
		return 1
	}
	return -1
}

func parseVersion(v string) ([4]int, bool) {
	var p [4]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	split := strings.SplitN(v, "-", 2)
	nums := strings.Split(split[0], ".")
	if len(nums) != 3 {
		return p, false
	}
	for i, n := range nums {
		if n == "" {
			return p, false
		}
		value := 0
		for _, r := range n {
			if r < '0' || r > '9' {
				return p, false
			}
			value = value*10 + int(r-'0')
		}
		p[i] = value
	}
	if len(split) > 1 {
		if split[1] == "" {
			return p, false
		}
		// Release candidates sort below the corresponding final release.
		if strings.HasPrefix(strings.ToLower(split[1]), "rc") {
			p[3] = -1
		} else {
			p[3] = -2
		}
	}
	return p, true
}

// SignEnvelope is used by the release tooling. The private key must never be embedded in the application.
func SignEnvelope(payload []byte, privateKey ed25519.PrivateKey) ([]byte, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid Ed25519 private key")
	}
	var m Manifest
	if err := json.Unmarshal(payload, &m); err != nil {
		return nil, err
	}
	if err := ValidateManifest(m); err != nil {
		return nil, err
	}
	var canonical bytes.Buffer
	if err := json.Compact(&canonical, payload); err != nil {
		return nil, err
	}
	sig := ed25519.Sign(privateKey, canonical.Bytes())
	return json.MarshalIndent(Envelope{Payload: canonical.Bytes(), Signature: base64.StdEncoding.EncodeToString(sig)}, "", "  ")
}
