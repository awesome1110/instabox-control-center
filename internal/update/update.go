package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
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
	"regexp"
	"strings"
	"time"
)

//go:embed update-ed25519-public.pem
var publicPEM []byte

var shaPattern = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)

type Manifest struct {
	Product     string    `json:"product"`
	Version     string    `json:"version"`
	Channel     string    `json:"channel"`
	OS          string    `json:"os"`
	Arch        string    `json:"arch"`
	URL         string    `json:"url"`
	SHA256      string    `json:"sha256"`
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
