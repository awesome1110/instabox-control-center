package desktopviewer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestViewerIsLoopbackAndServesFullScreenWrapper(t *testing.T) {
	m := NewManager()
	stream := Stream{URL: "https://instabox.sh/desktop/session", ExpiresAt: time.Now().Add(time.Hour)}
	viewerURL, err := m.Start("machine-1", stream, func() (Stream, error) { return stream, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.CloseAll()
	if !strings.HasPrefix(viewerURL, "http://127.0.0.1:") {
		t.Fatalf("viewer must bind to loopback: %s", viewerURL)
	}
	resp, err := http.Get(viewerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("page status=%d", resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(b), "requestFullscreen") || !strings.Contains(string(b), "iframe") {
		t.Fatal("viewer wrapper lacks full-screen iframe")
	}
}

func TestSessionEndpointReturnsCurrentStreamAndNoStore(t *testing.T) {
	m := NewManager()
	stream := Stream{URL: "https://instabox.sh/desktop/one", ExpiresAt: time.Now().Add(time.Hour), DisplayWidth: 1920, DisplayHeight: 1080, DisplayVerified: true}
	viewerURL, err := m.Start("machine-1", stream, func() (Stream, error) { return stream, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.CloseAll()
	base := strings.TrimSuffix(viewerURL, "/")
	resp, err := http.Get(base + "/session")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("Cache-Control") == "" {
		t.Fatal("session endpoint must be no-store")
	}
	var got struct {
		URL             string    `json:"url"`
		ExpiresAt       time.Time `json:"expiresAt"`
		DisplayWidth    int       `json:"displayWidth"`
		DisplayHeight   int       `json:"displayHeight"`
		DisplayVerified bool      `json:"displayVerified"`
		DisplayError    string    `json:"displayError"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.URL != stream.URL || got.ExpiresAt.IsZero() {
		t.Fatalf("unexpected session payload: %+v", got)
	}
	if got.DisplayWidth != 1920 || got.DisplayHeight != 1080 || !got.DisplayVerified {
		t.Fatalf("viewer did not receive the verified active display mode: %+v", got)
	}
}

func TestViewerRenewsLinkAndReplacesURL(t *testing.T) {
	m := NewManager()
	var calls atomic.Int32
	first := Stream{URL: "https://instabox.sh/desktop/old", ExpiresAt: time.Now().Add(time.Minute), DisplayWidth: 1920, DisplayHeight: 1080, DisplayVerified: true}
	second := Stream{URL: "https://instabox.sh/desktop/new", ExpiresAt: time.Now().Add(time.Hour)}
	viewerURL, err := m.Start("machine-1", first, func() (Stream, error) { calls.Add(1); return second, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.CloseAll()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		resp, getErr := http.Get(strings.TrimSuffix(viewerURL, "/") + "/session")
		if getErr == nil {
			var got struct {
				URL             string `json:"url"`
				DisplayWidth    int    `json:"displayWidth"`
				DisplayHeight   int    `json:"displayHeight"`
				DisplayVerified bool   `json:"displayVerified"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&got)
			resp.Body.Close()
			if got.URL == second.URL {
				if got.DisplayWidth != 1920 || got.DisplayHeight != 1080 || !got.DisplayVerified {
					t.Fatalf("renewal lost the verified display mode: %+v", got)
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("stream was not renewed; calls=%d", calls.Load())
}

func TestRejectsInsecureOrExpiredStream(t *testing.T) {
	m := NewManager()
	_, err := m.Start("machine-1", Stream{URL: "http://instabox.sh/desktop", ExpiresAt: time.Now().Add(time.Hour)}, func() (Stream, error) { return Stream{}, nil }, nil)
	if err == nil {
		t.Fatal("insecure URL accepted")
	}
	_, err = m.Start("machine-1", Stream{URL: "https://instabox.sh/desktop", ExpiresAt: time.Now().Add(-time.Minute)}, func() (Stream, error) { return Stream{}, nil }, nil)
	if err == nil {
		t.Fatal("expired stream accepted")
	}
}

func TestCloseRevokesStream(t *testing.T) {
	m := NewManager()
	var revoked atomic.Bool
	stream := Stream{URL: "https://instabox.sh/desktop/session", ExpiresAt: time.Now().Add(time.Hour)}
	_, err := m.Start("machine-1", stream, func() (Stream, error) { return stream, nil }, func() error { revoked.Store(true); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Close("machine-1"); err != nil {
		t.Fatal(err)
	}
	if !revoked.Load() {
		t.Fatal("closing viewer did not revoke provider links")
	}
}

func TestRejectsWrongHostAndOrigin(t *testing.T) {
	m := NewManager()
	stream := Stream{URL: "https://instabox.sh/desktop/session", ExpiresAt: time.Now().Add(time.Hour)}
	viewerURL, err := m.Start("machine-1", stream, func() (Stream, error) { return stream, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.CloseAll()
	u := strings.TrimSuffix(viewerURL, "/") + "/session"
	req := httptest.NewRequest(http.MethodGet, u, nil)
	req.Host = "evil.example"
	w := httptest.NewRecorder()
	m.mu.Lock()
	s := m.sessions["machine-1"]
	m.mu.Unlock()
	s.handleSession(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("wrong host status=%d", w.Code)
	}
}

func TestViewerAcceptsProviderURLWithFragment(t *testing.T) {
	m := NewManager()
	stream := Stream{URL: "https://desktop.instabox.sh/view/session#ticket", ExpiresAt: time.Now().Add(time.Hour)}
	viewerURL, err := m.Start("machine-fragment", stream, func() (Stream, error) { return stream, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.CloseAll()
	if !strings.HasPrefix(viewerURL, "http://127.0.0.1:") {
		t.Fatalf("unexpected local viewer URL: %s", viewerURL)
	}
}

func TestViewerSupportsWindowAndFullscreenSwitching(t *testing.T) {
	for _, required := range []string{"requestFullscreen", "exitFullscreen", "Switch to windowed mode", "Enter full screen", "fullscreenchange", "displayWidth", "displayVerified", "Resolution warning"} {
		if !strings.Contains(viewerHTML, required) {
			t.Errorf("viewer is missing display-mode behavior %q", required)
		}
	}
}

type fakeFiles struct {
	dir, name string
	body      string
}

func (f *fakeFiles) Upload(_ context.Context, dir, name string, r io.Reader) error {
	b, _ := io.ReadAll(r)
	f.dir, f.name, f.body = dir, name, string(b)
	return nil
}
func (f *fakeFiles) Exists(_ context.Context, p string) error {
	if p != "/home/u/a.txt" {
		return errors.New("not a file")
	}
	return nil
}
func (f *fakeFiles) Download(_ context.Context, _ string, w io.Writer) error {
	_, err := io.WriteString(w, "remote-data")
	return err
}

func TestViewerFileTransfer(t *testing.T) {
	m := NewManager()
	ff := &fakeFiles{}
	m.SetFiles(func(string) (FileTransfer, error) { return ff, nil })
	stream := Stream{URL: "https://instabox.sh/desktop/x", ExpiresAt: time.Now().Add(time.Hour)}
	viewerURL, err := m.Start("m1", stream, func() (Stream, error) { return stream, nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.CloseAll()
	base := strings.TrimSuffix(viewerURL, "/")

	// Upload needs the custom header.
	resp, _ := http.Post(base+"/files/upload?dir=~/Up&name=a.txt", "application/octet-stream", strings.NewReader("hello"))
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("upload without header: %d", resp.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodPost, base+"/files/upload?dir=~/Up&name=a.txt", strings.NewReader("hello"))
	req.Header.Set("X-Requested-With", "instabox-viewer")
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("upload: %v %v", err, resp)
	}
	if ff.dir != "~/Up" || ff.name != "a.txt" || ff.body != "hello" {
		t.Fatalf("upload args %+v", ff)
	}
	resp, _ = http.Get(base + "/files/download?path=/home/u/a.txt")
	b, _ := io.ReadAll(resp.Body)
	if string(b) != "remote-data" || !strings.Contains(resp.Header.Get("Content-Disposition"), "a.txt") {
		t.Fatalf("download %q %v", b, resp.Header)
	}
	resp, _ = http.Get(base + "/files/download?path=/nope&check=1")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing file status %d", resp.StatusCode)
	}
	// Without a resolver the endpoints do not exist.
	m2 := NewManager()
	u2, _ := m2.Start("m2", stream, func() (Stream, error) { return stream, nil }, nil)
	defer m2.CloseAll()
	resp, _ = http.Get(strings.TrimSuffix(u2, "/") + "/files/download?path=/x")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("disabled files status %d", resp.StatusCode)
	}
}
