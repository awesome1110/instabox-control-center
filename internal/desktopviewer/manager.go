package desktopviewer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRenewBefore = 5 * time.Minute
	RenewRetryDelay    = 30 * time.Second
)

type Stream struct {
	URL             string    `json:"url"`
	ExpiresAt       time.Time `json:"expiresAt"`
	DisplayWidth    int       `json:"-"`
	DisplayHeight   int       `json:"-"`
	DisplayVerified bool      `json:"-"`
	DisplayError    string    `json:"-"`
}

type RenewFunc func() (Stream, error)
type RevokeFunc func() error

// RetryError lets the provider adapter preserve a server-supplied retry delay
// (for example Retry-After) without coupling this viewer package to core.APIError.
type RetryError struct {
	Err   error
	After time.Duration
}

func (e RetryError) Error() string {
	if e.Err == nil {
		return "remote desktop link renewal failed"
	}
	return e.Err.Error()
}
func (e RetryError) Unwrap() error { return e.Err }

type Info struct {
	Active    bool
	ExpiresAt time.Time
	Error     string
	ViewerURL string
}

type Manager struct {
	files    func(machineID string) (FileTransfer, error)
	mu       sync.Mutex
	sessions map[string]*session
	lead     time.Duration
}

type session struct {
	files     func(machineID string) (FileTransfer, error)
	machineID string
	stream    Stream
	renew     RenewFunc
	revoke    RevokeFunc
	listener  net.Listener
	server    *http.Server
	baseURL   string
	token     string
	ctx       context.Context
	cancel    context.CancelFunc
	mu        sync.RWMutex
	lastError string
	closed    bool
}

func NewManager() *Manager {
	return &Manager{sessions: map[string]*session{}, lead: DefaultRenewBefore}
}

// Start creates a loopback-only viewer page. The provider stream URL remains in
// memory and is delivered only to the local iframe; it is never written to disk
// or placed on a process command line.
func (m *Manager) Start(machineID string, initial Stream, renew RenewFunc, revoke RevokeFunc) (string, error) {
	if strings.TrimSpace(machineID) == "" || renew == nil {
		return "", errors.New("machine and stream renewal callback are required")
	}
	if err := validateStream(initial); err != nil {
		return "", err
	}
	var tokenBytes [32]byte
	if _, err := rand.Read(tokenBytes[:]); err != nil {
		return "", fmt.Errorf("create local viewer token: %w", err)
	}
	token := hex.EncodeToString(tokenBytes[:])
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("start local desktop viewer: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{files: m.files, machineID: machineID, stream: initial, renew: renew, revoke: revoke, listener: listener, token: token, ctx: ctx, cancel: cancel}
	s.baseURL = "http://" + listener.Addr().String() + "/" + token
	mux := http.NewServeMux()
	mux.HandleFunc("/"+token+"/", s.handlePage)
	mux.HandleFunc("/"+token+"/session", s.handleSession)
	mux.HandleFunc("/"+token+"/files/upload", s.handleUpload)
	mux.HandleFunc("/"+token+"/files/download", s.handleDownload)
	s.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	m.mu.Lock()
	if old := m.sessions[machineID]; old != nil {
		delete(m.sessions, machineID)
		old.close(false)
	}
	m.sessions[machineID] = s
	m.mu.Unlock()
	go func() { _ = s.server.Serve(listener) }()
	go s.renewLoop(m.lead)
	return s.baseURL + "/", nil
}

func validateStream(stream Stream) error {
	u, err := url.Parse(strings.TrimSpace(stream.URL))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return errors.New("InstaBox returned an invalid remote desktop URL; a valid HTTPS URL is required")
	}
	if stream.ExpiresAt.IsZero() {
		return errors.New("InstaBox returned a desktop link without a valid expiry")
	}
	if !stream.ExpiresAt.After(time.Now().UTC()) {
		return errors.New("InstaBox returned an expired remote desktop link")
	}
	return nil
}

func (s *session) hostAllowed(r *http.Request) bool {
	return r.Host == s.listener.Addr().String()
}

func (s *session) originAllowed(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == "http" && u.Host == s.listener.Addr().String()
}

func (s *session) handlePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !s.hostAllowed(r) || !s.originAllowed(r) || r.URL.Path != "/"+s.token+"/" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; frame-src https:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	_, _ = w.Write([]byte(viewerHTML))
}

func (s *session) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !s.hostAllowed(r) || !s.originAllowed(r) || r.URL.Path != "/"+s.token+"/session" {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	s.mu.RLock()
	payload := struct {
		URL             string    `json:"url"`
		ExpiresAt       time.Time `json:"expiresAt"`
		Error           string    `json:"error,omitempty"`
		Closed          bool      `json:"closed"`
		DisplayWidth    int       `json:"displayWidth,omitempty"`
		DisplayHeight   int       `json:"displayHeight,omitempty"`
		DisplayVerified bool      `json:"displayVerified,omitempty"`
		DisplayError    string    `json:"displayError,omitempty"`
	}{
		URL: s.stream.URL, ExpiresAt: s.stream.ExpiresAt, Error: s.lastError, Closed: s.closed,
		DisplayWidth: s.stream.DisplayWidth, DisplayHeight: s.stream.DisplayHeight,
		DisplayVerified: s.stream.DisplayVerified, DisplayError: s.stream.DisplayError,
	}
	s.mu.RUnlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *session) renewLoop(lead time.Duration) {
	for {
		s.mu.RLock()
		expires := s.stream.ExpiresAt
		closed := s.closed
		s.mu.RUnlock()
		if closed {
			return
		}
		delay := time.Until(expires.Add(-lead))
		if delay < 0 {
			delay = 0
		}
		timer := time.NewTimer(delay)
		select {
		case <-s.ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return
		case <-timer.C:
		}
		if s.renew == nil {
			return
		}
		stream, err := s.renew()
		if err == nil {
			err = validateStream(stream)
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return
		}
		if err != nil {
			s.lastError = "Automatic remote-control link renewal failed: " + err.Error()
			s.mu.Unlock()
			retryDelay := RenewRetryDelay
			var retryErr RetryError
			if errors.As(err, &retryErr) && retryErr.After > retryDelay {
				retryDelay = retryErr.After
			}
			timer := time.NewTimer(retryDelay)
			select {
			case <-s.ctx.Done():
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				return
			case <-timer.C:
			}
			continue
		}
		if stream.DisplayWidth == 0 {
			stream.DisplayWidth = s.stream.DisplayWidth
		}
		if stream.DisplayHeight == 0 {
			stream.DisplayHeight = s.stream.DisplayHeight
		}
		if !stream.DisplayVerified {
			stream.DisplayVerified = s.stream.DisplayVerified
		}
		if stream.DisplayError == "" {
			stream.DisplayError = s.stream.DisplayError
		}
		s.stream = stream
		s.lastError = ""
		s.mu.Unlock()
	}
}

func (s *session) close(revoke bool) error {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.cancel()
	}
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = s.server.Shutdown(ctx)
	cancel()
	_ = s.listener.Close()
	if revoke && s.revoke != nil {
		return s.revoke()
	}
	return nil
}

func (m *Manager) Info(machineID string) Info {
	m.mu.Lock()
	s := m.sessions[machineID]
	m.mu.Unlock()
	if s == nil {
		return Info{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Info{Active: !s.closed, ExpiresAt: s.stream.ExpiresAt, Error: s.lastError, ViewerURL: s.baseURL + "/"}
}

func (m *Manager) Close(machineID string) error {
	m.mu.Lock()
	s := m.sessions[machineID]
	delete(m.sessions, machineID)
	m.mu.Unlock()
	if s == nil {
		return nil
	}
	return s.close(true)
}

func (m *Manager) CloseAll() error {
	m.mu.Lock()
	all := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		all = append(all, s)
	}
	m.sessions = map[string]*session{}
	m.mu.Unlock()
	var first error
	for _, s := range all {
		if err := s.close(true); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// FileTransfer moves files to and from the VPS behind a viewer session.
type FileTransfer interface {
	Upload(ctx context.Context, remoteDir, name string, r io.Reader) error
	Exists(ctx context.Context, remotePath string) error
	Download(ctx context.Context, remotePath string, w io.Writer) error
}

// SetFiles enables the viewer's file panel. resolve returns the transfer client
// for a machine, or an error explaining why transfers are unavailable.
func (m *Manager) SetFiles(resolve func(machineID string) (FileTransfer, error)) {
	m.mu.Lock()
	m.files = resolve
	m.mu.Unlock()
}

const maxUploadBytes = 8 << 30

func (s *session) fileClient(w http.ResponseWriter, r *http.Request, method string) (FileTransfer, bool) {
	if r.Method != method || !s.hostAllowed(r) || !s.originAllowed(r) || s.files == nil {
		http.Error(w, "not found", http.StatusNotFound)
		return nil, false
	}
	if method == http.MethodPost && r.Header.Get("X-Requested-With") != "instabox-viewer" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return nil, false
	}
	c, err := s.files(s.machineID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return nil, false
	}
	return c, true
}

func (s *session) handleUpload(w http.ResponseWriter, r *http.Request) {
	c, ok := s.fileClient(w, r, http.MethodPost)
	if !ok {
		return
	}
	q := r.URL.Query()
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := c.Upload(r.Context(), q.Get("dir"), q.Get("name"), r.Body); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *session) handleDownload(w http.ResponseWriter, r *http.Request) {
	c, ok := s.fileClient(w, r, http.MethodGet)
	if !ok {
		return
	}
	p := r.URL.Query().Get("path")
	if err := c.Exists(r.Context(), p); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if r.URL.Query().Get("check") == "1" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	name := path.Base(strings.ReplaceAll(strings.TrimRight(p, "/"), `\`, "/"))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_ = c.Download(r.Context(), p, w)
}
