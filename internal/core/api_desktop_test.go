package core

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDesktopStartUsesConfiguredDimensions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/machines/m_test/desktop" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "workspace-key" {
			t.Fatalf("workspace key not used")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["action"] != "start" || body["width"] != float64(1920) || body["height"] != float64(1080) {
			t.Fatalf("unexpected desktop start body: %#v", body)
		}
		_, _ = w.Write([]byte(`{"installed":true,"running":true,"width":1920,"height":1080}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	status, err := api.StartDesktop("workspace-key", "m_test", 1920, 1080)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Running || status.Width != 1920 || status.Height != 1080 {
		t.Fatalf("unexpected status: %+v", status)
	}
}

func TestDesktopStreamCreateAndRevoke(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("X-API-Key") != "workspace-key" {
			t.Fatal("wrong API key")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/machines/m_test/desktop/stream":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["viewOnly"] != false || body["ttlSeconds"] != float64(DesktopStreamTTLSeconds) {
				t.Fatalf("unexpected stream body: %#v", body)
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = fmt.Fprintf(w, `{"url":"https://instabox.sh/desktop/test-ticket","expiresAt":%q}`, time.Now().UTC().Add(24*time.Hour).Format(time.RFC3339))
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/machines/m_test/desktop/stream":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	stream, err := api.CreateDesktopStream("workspace-key", "m_test", false, DesktopStreamTTLSeconds)
	if err != nil {
		t.Fatal(err)
	}
	if stream.URL != "https://instabox.sh/desktop/test-ticket" || stream.ExpiresAt.IsZero() {
		t.Fatalf("unexpected stream: %+v", stream)
	}
	if err := api.RevokeDesktopStreams("workspace-key", "m_test"); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("request count=%d, want 2", calls)
	}
}

func TestDesktopDimensionsAndTTLAreBounded(t *testing.T) {
	api := NewAPI()
	if _, err := api.StartDesktop("k", "m", 799, 800); err == nil {
		t.Fatal("too-small width accepted")
	}
	if _, err := api.StartDesktop("k", "m", 1280, 1601); err == nil {
		t.Fatal("too-large height accepted")
	}
	if _, err := api.CreateDesktopStream("k", "m", false, 59); err == nil {
		t.Fatal("too-short link lifetime accepted")
	}
	if _, err := api.CreateDesktopStream("k", "m", false, 86401); err == nil {
		t.Fatal("too-long link lifetime accepted")
	}
}

func TestDesktopStreamAcceptsFragmentAndWrappedSnakeCaseExpiry(t *testing.T) {
	expires := time.Now().UTC().Add(30 * time.Minute)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/machines/m_test/desktop/stream" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_, _ = fmt.Fprintf(w, `{"data":{"url":"https://desktop.instabox.sh/view/session#ticket","expires_at":%q}}`, expires.Format(time.RFC3339Nano))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	stream, err := api.CreateDesktopStream("workspace-key", "m_test", false, 3600)
	if err != nil {
		t.Fatal(err)
	}
	if stream.URL != "https://desktop.instabox.sh/view/session#ticket" || !stream.ExpiresAt.Equal(expires) {
		t.Fatalf("unexpected parsed stream: %+v", stream)
	}
}

func TestDesktopStreamAcceptsUnixMillisecondExpiry(t *testing.T) {
	expires := time.Now().UTC().Add(20 * time.Minute).Truncate(time.Millisecond)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"streamUrl":"https://desktop.instabox.sh/view/session","expiresAt":%d}`, expires.UnixMilli())
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	stream, err := api.CreateDesktopStream("workspace-key", "m_test", false, 3600)
	if err != nil {
		t.Fatal(err)
	}
	if !stream.ExpiresAt.Equal(expires) {
		t.Fatalf("expiry=%s want=%s", stream.ExpiresAt, expires)
	}
}

func TestDesktopStreamValidationExplainsInsecureURL(t *testing.T) {
	err := validateProviderDesktopStream(DesktopStream{URL: "http://desktop.instabox.sh/view", ExpiresAt: time.Now().Add(time.Hour)})
	if err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected specific HTTPS validation error, got %v", err)
	}
}

func TestRunCommandUsesMachineExecAPI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/machines/m_test/exec" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-API-Key") != "workspace-key" {
			t.Fatal("workspace key not used")
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["cmd"] != "printf hello" || body["timeoutSeconds"] != float64(12) {
			t.Fatalf("unexpected exec request body: %#v", body)
		}
		_, _ = w.Write([]byte(`{"stdout":"hello","stderr":"","exitCode":0,"timedOut":false,"truncated":false}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	result, err := api.RunCommand("workspace-key", "m_test", "printf hello", 12)
	if err != nil {
		t.Fatal(err)
	}
	if result.Stdout != "hello" || result.ExitCode != 0 || result.TimedOut || result.Truncated {
		t.Fatalf("unexpected exec result: %+v", result)
	}
}

func TestResizeDesktopSelectsAndVerifiesActiveVNCOutputMode(t *testing.T) {
	var gotCommand string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/machines/m_test/exec" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Cmd            string `json:"cmd"`
			TimeoutSeconds int    `json:"timeoutSeconds"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		gotCommand = body.Cmd
		if body.TimeoutSeconds != 20 {
			t.Fatalf("timeout=%d, want 20", body.TimeoutSeconds)
		}
		_, _ = w.Write([]byte(`{"stdout":"__INSTA_XRANDR_OUTPUT__=VNC-0\n__INSTA_XRANDR_CURRENT__=1920x1080\n","stderr":"","exitCode":0,"timedOut":false,"truncated":false}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	status, err := api.ResizeDesktop("workspace-key", "m_test", 1920, 1080)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Reported || status.Width != 1920 || status.Height != 1080 {
		t.Fatalf("unexpected verified output mode: %+v", status)
	}
	for _, required := range []string{
		"DISPLAY=:1",
		"xrandr --query",
		"xrandr --output \"$output\" --mode \"$requested\" --pos 0x0",
		"__INSTA_XRANDR_CURRENT__",
	} {
		if !strings.Contains(gotCommand, required) {
			t.Fatalf("resize command omitted %q: %s", required, gotCommand)
		}
	}
	if strings.Contains(gotCommand, "xrandr --fb") {
		t.Fatalf("resize must select the active VNC output mode, not only enlarge the framebuffer: %s", gotCommand)
	}
}

func TestResizeDesktopDoesNotMistakeFramebufferForActiveOutputMode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Screen 0 can report a 1920x1080 framebuffer while the connected
		// VNC output is still only 640x480. Only the output marker is trusted.
		_, _ = w.Write([]byte(`{"stdout":"Screen 0: minimum 32 x 32, current 1920 x 1080, maximum 32768 x 32768\nVNC-0 connected 640x480+0+0 (normal left inverted right x axis y axis)\n  1920x1080 60.00 +\n  640x480 60.00*\n__INSTA_XRANDR_OUTPUT__=VNC-0\n__INSTA_XRANDR_CURRENT__=640x480\n","stderr":"XRandR output VNC-0 remains at 640x480 instead of 1920x1080.","exitCode":14,"timedOut":false,"truncated":false}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	status, err := api.ResizeDesktop("workspace-key", "m_test", 1920, 1080)
	if err == nil || !strings.Contains(err.Error(), "remains at 640x480") {
		t.Fatalf("expected active output mismatch, got %v", err)
	}
	if !status.Reported || status.Width != 640 || status.Height != 480 {
		t.Fatalf("must report actual VNC output mode, not the larger root framebuffer: %+v", status)
	}
}

func TestResizeDesktopReportsCurrentOutputWhenModeCannotBeActivated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"stdout":"__INSTA_XRANDR_OUTPUT__=VNC-0\n__INSTA_XRANDR_CURRENT__=1280x800\n","stderr":"Requested mode 1920x1080 is not available on connected output VNC-0.","exitCode":12,"timedOut":false,"truncated":false}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	status, err := api.ResizeDesktop("workspace-key", "m_test", 1920, 1080)
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("expected unavailable-mode error, got %v", err)
	}
	if !status.Reported || status.Width != 1280 || status.Height != 800 {
		t.Fatalf("actual output mode should still be reported: %+v", status)
	}
}

func TestResizeDesktopRejectsOutOfRangeDimensionsBeforeExec(t *testing.T) {
	api := NewAPI()
	if _, err := api.ResizeDesktop("k", "m", 799, 800); err == nil {
		t.Fatal("too-small width accepted")
	}
	if _, err := api.ResizeDesktop("k", "m", 1280, 1601); err == nil {
		t.Fatal("too-large height accepted")
	}
}

func TestRunCommandAcceptsWrappedResponseAndValidatesExitCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"stdout":"wrapped","stderr":"","exitCode":7,"timedOut":false,"truncated":true}}`))
	}))
	defer srv.Close()
	api := NewAPI()
	api.base = srv.URL + "/v1"
	result, err := api.RunCommand("k", "m", "false", 5)
	if err != nil {
		t.Fatal(err)
	}
	if result.Stdout != "wrapped" || result.ExitCode != 7 || !result.Truncated {
		t.Fatalf("unexpected wrapped exec result: %+v", result)
	}
}
