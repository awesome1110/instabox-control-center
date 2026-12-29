package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// API implements the documented InstaBox REST API. It never logs credentials.
type API struct {
	base       string
	client     *http.Client
	longClient *http.Client
	rateMu     sync.Mutex
	rateLimits map[string]time.Time // keyed by a SHA-256 digest of the workspace key, never the key itself
}

type RemoteMachine struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	State         string    `json:"state"`
	OperationID   string    `json:"operationId"`
	OrgID         string    `json:"orgId"`
	Region        string    `json:"region"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	CooldownUntil time.Time `json:"cooldownUntil"`
	MaxRunMinutes int       `json:"maxRunMinutes"`
	RunStartedAt  time.Time `json:"runStartedAt"`
	Template      struct {
		ID string `json:"id"`
	} `json:"template"`
	Spec struct {
		VCPUs             int `json:"vcpus"`
		MemMiB            int `json:"memMiB"`
		PersistentDiskGiB int `json:"persistentDiskGiB"`
		RootDiskGiB       int `json:"rootDiskGiB"`
	} `json:"spec"`
	Runtime struct {
		Ready              bool      `json:"ready"`
		ProcessesPreserved *bool     `json:"processesPreserved"`
		CooldownUntil      time.Time `json:"cooldownUntil"`
		MaxRunMinutes      int       `json:"maxRunMinutes"`
		RunStartedAt       time.Time `json:"runStartedAt"`
	} `json:"runtime"`
}

func (m RemoteMachine) ProviderCooldownUntil() time.Time {
	if !m.CooldownUntil.IsZero() {
		return m.CooldownUntil.UTC()
	}
	return m.Runtime.CooldownUntil.UTC()
}
func (m RemoteMachine) ProviderMaxRunMinutes() int {
	if m.MaxRunMinutes > 0 {
		return m.MaxRunMinutes
	}
	return m.Runtime.MaxRunMinutes
}
func (m RemoteMachine) ProviderRunStartedAt() time.Time {
	if !m.RunStartedAt.IsZero() {
		return m.RunStartedAt.UTC()
	}
	return m.Runtime.RunStartedAt.UTC()
}

type ProviderOperation struct {
	ID        string          `json:"id"`
	MachineID string          `json:"machineId"`
	Type      string          `json:"type"`
	State     string          `json:"state"`
	Phase     string          `json:"phase"`
	Error     json.RawMessage `json:"error"`
	CreatedAt time.Time       `json:"createdAt"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// SSHHostTrust is the provider's SSH host-certificate authority information.
type SSHHostTrust struct {
	Type       string   `json:"type"`
	PublicKey  string   `json:"publicKey"`
	Principals []string `json:"principals"`
}

// SSHCertificateTTLSeconds is the requested provider certificate lifetime (24 hours).
// InstaBox accepts ttlSeconds from 1 through 86,400 seconds.
const SSHCertificateTTLSeconds = 24 * 60 * 60

// SSHConnection is a provider-issued SSH certificate and its authoritative expiry.
type SSHConnection struct {
	ID          string       `json:"id"`
	MachineID   string       `json:"machineId"`
	Transport   string       `json:"transport"`
	Host        string       `json:"host"`
	Port        int          `json:"port"`
	Username    string       `json:"username"`
	Certificate string       `json:"certificate"`
	ExpiresAt   time.Time    `json:"expiresAt"`
	HostTrust   SSHHostTrust `json:"hostTrust"`
}

// DesktopStatus is the provider's reported state after requesting desktop startup.
type DesktopStatus struct {
	Installed     bool   `json:"installed"`
	Running       bool   `json:"running"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Reported      bool   `json:"-"`
	ResizeApplied bool   `json:"-"`
	ResizeError   string `json:"-"`
}

// DesktopStream is a short-lived bearer URL for the provider-hosted desktop viewer.
// The URL must remain in memory and must never be logged or persisted.
type DesktopStream struct {
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

const (
	DesktopStreamTTLSeconds = 24 * 60 * 60
	DesktopMinWidth         = 800
	DesktopMaxWidth         = 2560
	DesktopMinHeight        = 600
	DesktopMaxHeight        = 1600
)

type APIError struct {
	Status         int
	Code           string
	Message        string
	Hint           string
	RequestID      string
	OperationID    string
	RequiredScopes []string
	Retryable      bool
	RetryAfter     time.Duration
	CooldownUntil  time.Time
}

func (e *APIError) Error() string {
	if e.Code != "" {
		message := e.Message
		if len(e.RequiredScopes) > 0 {
			if message != "" {
				message += " · "
			}
			message += "Required scopes: " + strings.Join(e.RequiredScopes, ", ")
		}
		if e.Hint != "" {
			if message != "" {
				message += " · "
			}
			message += "Hint: " + e.Hint
		}
		if message != "" {
			return fmt.Sprintf("InstaBox API %d (%s): %s", e.Status, e.Code, message)
		}
		return fmt.Sprintf("InstaBox API %d (%s)", e.Status, e.Code)
	}
	if e.Message != "" {
		return fmt.Sprintf("InstaBox API %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("InstaBox API HTTP %d", e.Status)
}

func Backoff(err error) time.Duration {
	var ae *APIError
	if errors.As(err, &ae) && ae.RetryAfter > 0 {
		return ae.RetryAfter
	}
	return 0
}

func NewAPI() *API {
	noRedirect := func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &API{
		base:       "https://api.instabox.sh/v1",
		client:     &http.Client{Timeout: 15 * time.Second, CheckRedirect: noRedirect},
		longClient: &http.Client{Timeout: 40 * time.Second, CheckRedirect: noRedirect},
		rateLimits: map[string]time.Time{},
	}
}

func (a *API) request(key, method, path string, body any, idem string, out any) error {
	return a.requestWithClient(a.client, key, method, path, body, idem, out)
}

func (a *API) throttleKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return string(h[:])
}

func (a *API) RateLimitUntil(key string) time.Time {
	a.rateMu.Lock()
	defer a.rateMu.Unlock()
	return a.rateLimits[a.throttleKey(key)]
}

func (a *API) recordRateLimit(key string, delay time.Duration) time.Time {
	if delay <= 0 {
		delay = 15 * time.Second
	}
	until := time.Now().UTC().Add(delay)
	a.rateMu.Lock()
	k := a.throttleKey(key)
	if old := a.rateLimits[k]; old.After(until) {
		until = old
	}
	a.rateLimits[k] = until
	a.rateMu.Unlock()
	return until
}

func (a *API) clearRateLimit(key string) {
	a.rateMu.Lock()
	k := a.throttleKey(key)
	// A concurrent successful request must not clear another request's active Retry-After window.
	if until := a.rateLimits[k]; !until.After(time.Now().UTC()) {
		delete(a.rateLimits, k)
	}
	a.rateMu.Unlock()
}

func (a *API) requestWithClient(client *http.Client, key, method, path string, body any, idem string, out any) error {
	return a.requestWithClientContext(context.Background(), client, key, method, path, body, idem, out)
}

func (a *API) requestWithContext(ctx context.Context, key, method, path string, body any, idem string, out any) error {
	return a.requestWithClientContext(ctx, a.client, key, method, path, body, idem, out)
}

func (a *API) requestWithClientContext(ctx context.Context, client *http.Client, key, method, path string, body any, idem string, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	safeRead := method == http.MethodGet || method == http.MethodHead
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if until := a.RateLimitUntil(key); until.After(time.Now().UTC()) {
			remaining := time.Until(until)
			if !safeRead || remaining > 2*time.Second || attempt >= 2 {
				return &APIError{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "workspace rate limit is active", RetryAfter: remaining}
			}
			if err := waitContext(ctx, remaining); err != nil {
				return err
			}
		}
		err := a.requestOnceContext(ctx, client, key, method, path, body, idem, out)
		if err == nil {
			a.clearRateLimit(key)
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var ae *APIError
		if errors.As(err, &ae) {
			if ae.Status == http.StatusTooManyRequests && ae.Code != "machine_cooldown" {
				originalRetryAfter := ae.RetryAfter
				until := a.recordRateLimit(key, originalRetryAfter)
				if originalRetryAfter <= 0 {
					ae.RetryAfter = time.Until(until)
				}
				if safeRead && attempt < 2 && ae.RetryAfter > 0 && ae.RetryAfter <= 2*time.Second {
					continue
				}
				return ae
			}
			if safeRead && attempt < 2 && (ae.Retryable || ae.Status == 502 || ae.Status == 503 || ae.Status == 504) {
				delay := 250*time.Millisecond*time.Duration(1<<attempt) + time.Duration(rand.Intn(250))*time.Millisecond
				if err := waitContext(ctx, delay); err != nil {
					return err
				}
				continue
			}
			return ae
		}
		if safeRead && attempt < 2 && strings.Contains(err.Error(), "network/TLS error") {
			delay := 250*time.Millisecond*time.Duration(1<<attempt) + time.Duration(rand.Intn(250))*time.Millisecond
			if err := waitContext(ctx, delay); err != nil {
				return err
			}
			continue
		}
		return err
	}
}

func waitContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (a *API) requestOnce(client *http.Client, key, method, path string, body any, idem string, out any) error {
	return a.requestOnceContext(context.Background(), client, key, method, path, body, idem, out)
}

func (a *API) requestOnceContext(ctx context.Context, client *http.Client, key, method, path string, body any, idem string, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("could not encode API request")
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, reader)
	if err != nil {
		return fmt.Errorf("invalid API request")
	}
	req.Header.Set("X-API-Key", key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idem != "" {
		req.Header.Set("Idempotency-Key", idem)
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("network/TLS error; request outcome may be unknown: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var payload struct {
			Error struct {
				Code              string    `json:"code"`
				Message           string    `json:"message"`
				Hint              string    `json:"hint"`
				RequestID         string    `json:"requestId"`
				OperationID       string    `json:"operationId"`
				RequiredScopes    []string  `json:"requiredScopes"`
				Retryable         bool      `json:"retryable"`
				RetryAfterSeconds float64   `json:"retryAfterSeconds"`
				CooldownUntil     time.Time `json:"cooldownUntil"`
			} `json:"error"`
			CooldownUntil time.Time `json:"cooldownUntil"`
		}
		b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
		_ = json.Unmarshal(b, &payload)
		d := time.Duration(0)
		if payload.Error.RetryAfterSeconds > 0 {
			d = time.Duration(payload.Error.RetryAfterSeconds * float64(time.Second))
		}
		if d == 0 {
			if n, e := strconv.ParseInt(res.Header.Get("Retry-After"), 10, 32); e == nil && n > 0 {
				d = time.Duration(n) * time.Second
			} else if t, e := http.ParseTime(res.Header.Get("Retry-After")); e == nil {
				d = time.Until(t)
			}
		}
		cooldownUntil := payload.Error.CooldownUntil
		if cooldownUntil.IsZero() {
			cooldownUntil = payload.CooldownUntil
		}
		if cooldownUntil.IsZero() && d > 0 && payload.Error.Code == "machine_cooldown" {
			cooldownUntil = time.Now().UTC().Add(d)
		}
		return &APIError{Status: res.StatusCode, Code: payload.Error.Code, Message: payload.Error.Message, Hint: payload.Error.Hint, RequestID: payload.Error.RequestID, OperationID: payload.Error.OperationID, RequiredScopes: payload.Error.RequiredScopes, Retryable: payload.Error.Retryable, RetryAfter: d, CooldownUntil: cooldownUntil.UTC()}
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil || len(b) >= 8<<20 {
		return fmt.Errorf("API response read failed or exceeded size limit")
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("unrecognized API response schema: %w", err)
	}
	return nil
}

func (a *API) Identity(key string) (string, error) {
	var v struct {
		UserID json.RawMessage `json:"userId"`
		Login  string          `json:"login"`
		OrgID  string          `json:"orgId"`
		Org    struct {
			ID string `json:"id"`
		} `json:"org"`
	}
	if err := a.request(key, http.MethodGet, "/me", nil, "", &v); err != nil {
		return "", err
	}
	if v.OrgID != "" {
		return v.OrgID, nil
	}
	if v.Org.ID != "" {
		return v.Org.ID, nil
	}
	if len(v.UserID) > 0 && string(v.UserID) != "null" {
		return strings.Trim(string(v.UserID), `"`), nil
	}
	if v.Login != "" {
		return v.Login, nil
	}
	return "verified-user", nil
}

func (a *API) Inventory(key string) ([]RemoteMachine, error) {
	var out []RemoteMachine
	seenCursor, seenID := map[string]bool{}, map[string]bool{}
	cursor := ""
	for page := 0; page < 1000; page++ {
		path := "/machines"
		if cursor != "" {
			path += "?cursor=" + url.QueryEscape(cursor)
		}
		var v struct {
			Machines      []RemoteMachine `json:"machines"`
			Items         []RemoteMachine `json:"items"`
			NextCursor    string          `json:"nextCursor"`
			NextCursorAlt string          `json:"next_cursor"`
			NextPageToken string          `json:"nextPageToken"`
			HasMore       bool            `json:"hasMore"`
			Data          struct {
				Machines   []RemoteMachine `json:"machines"`
				NextCursor string          `json:"nextCursor"`
				HasMore    bool            `json:"hasMore"`
			} `json:"data"`
		}
		if err := a.request(key, http.MethodGet, path, nil, "", &v); err != nil {
			return nil, err
		}
		rows := v.Machines
		if rows == nil {
			rows = v.Items
		}
		if rows == nil {
			rows = v.Data.Machines
		}
		if rows == nil {
			return nil, fmt.Errorf("inventory response did not contain a machines array")
		}
		for _, m := range rows {
			if m.ID == "" || m.Name == "" || m.State == "" || seenID[m.ID] {
				return nil, fmt.Errorf("inventory contained a missing or duplicate machine identity/state")
			}
			seenID[m.ID] = true
			out = append(out, m)
		}
		cursor = v.NextCursor
		if cursor == "" {
			cursor = v.NextCursorAlt
		}
		if cursor == "" {
			cursor = v.NextPageToken
		}
		if cursor == "" {
			cursor = v.Data.NextCursor
		}
		if v.Data.HasMore {
			v.HasMore = true
		}
		if cursor == "" {
			if v.HasMore {
				return nil, fmt.Errorf("provider reports more inventory but returned no cursor")
			}
			return out, nil
		}
		if seenCursor[cursor] {
			return nil, fmt.Errorf("inventory pagination cursor repeated")
		}
		seenCursor[cursor] = true
	}
	return nil, fmt.Errorf("inventory exceeded 1000-page safety limit")
}

func (a *API) Machine(key, machineID string) (RemoteMachine, error) {
	var raw json.RawMessage
	err := a.request(key, http.MethodGet, "/machines/"+url.PathEscape(machineID), nil, "", &raw)
	if err != nil {
		return RemoteMachine{}, err
	}
	var m RemoteMachine
	if err = json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("unrecognized machine detail response: %w", err)
	}
	if m.ID == "" {
		var wrapped struct {
			Machine RemoteMachine `json:"machine"`
			Data    RemoteMachine `json:"data"`
		}
		_ = json.Unmarshal(raw, &wrapped)
		if wrapped.Machine.ID != "" {
			m = wrapped.Machine
		} else if wrapped.Data.ID != "" {
			m = wrapped.Data
		}
	}
	if m.ID == "" {
		return m, fmt.Errorf("machine detail response omitted ID")
	}
	return m, nil
}

func (a *API) SubmitLifecycle(key, machineID, action, idem string) (ProviderOperation, error) {
	pathAction := ""
	switch action {
	case "Pause":
		pathAction = "suspend"
	case "Resume":
		pathAction = "resume"
	default:
		return ProviderOperation{}, fmt.Errorf("unsupported lifecycle action")
	}
	var raw json.RawMessage
	err := a.request(key, http.MethodPost, "/machines/"+url.PathEscape(machineID)+"/"+pathAction, nil, idem, &raw)
	if err != nil {
		return ProviderOperation{}, err
	}
	var op ProviderOperation
	if err = json.Unmarshal(raw, &op); err != nil {
		return op, fmt.Errorf("unrecognized provider operation response: %w", err)
	}
	if op.ID == "" {
		var wrapped struct {
			Operation ProviderOperation `json:"operation"`
			Data      ProviderOperation `json:"data"`
		}
		_ = json.Unmarshal(raw, &wrapped)
		if wrapped.Operation.ID != "" {
			op = wrapped.Operation
		} else if wrapped.Data.ID != "" {
			op = wrapped.Data
		}
	}
	if op.ID == "" || op.MachineID != "" && op.MachineID != machineID {
		return op, fmt.Errorf("provider accepted request but returned an invalid operation identity")
	}
	return op, nil
}

func (a *API) Operation(key, operationID string) (ProviderOperation, error) {
	var raw json.RawMessage
	err := a.requestWithClient(a.longClient, key, http.MethodGet, "/operations/"+url.PathEscape(operationID)+"?wait=25s", nil, "", &raw)
	if err != nil {
		return ProviderOperation{}, err
	}
	var op ProviderOperation
	if err = json.Unmarshal(raw, &op); err != nil {
		return op, fmt.Errorf("unrecognized provider operation response: %w", err)
	}
	if op.ID == "" {
		var wrapped struct {
			Operation ProviderOperation `json:"operation"`
			Data      ProviderOperation `json:"data"`
		}
		_ = json.Unmarshal(raw, &wrapped)
		if wrapped.Operation.ID != "" {
			op = wrapped.Operation
		} else if wrapped.Data.ID != "" {
			op = wrapped.Data
		}
	}
	if op.ID != "" && op.ID != operationID {
		return op, fmt.Errorf("provider operation ID mismatch")
	}
	return op, nil
}

// CreateSSHConnection requests a 24-hour SSH user certificate using the
// selected workspace's API key. It never uses the global InstaBox CLI session.
// StartDesktop starts the provider-managed graphical desktop at the requested
// dimensions. InstaBox leaves an already-running desktop unchanged, so the
// returned dimensions (when supplied) remain authoritative for that session.
func (a *API) StartDesktop(key, machineID string, width, height int) (DesktopStatus, error) {
	if width < DesktopMinWidth || width > DesktopMaxWidth || height < DesktopMinHeight || height > DesktopMaxHeight {
		return DesktopStatus{}, fmt.Errorf("desktop dimensions must be between %d×%d and %d×%d pixels", DesktopMinWidth, DesktopMinHeight, DesktopMaxWidth, DesktopMaxHeight)
	}
	var raw json.RawMessage
	body := struct {
		Action string `json:"action"`
		Width  int    `json:"width"`
		Height int    `json:"height"`
	}{Action: "start", Width: width, Height: height}
	path := "/machines/" + url.PathEscape(machineID) + "/desktop"
	if err := a.request(key, http.MethodPost, path, body, "", &raw); err != nil {
		return DesktopStatus{}, err
	}
	status := DesktopStatus{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &status); err != nil || (!status.Running && !status.Installed) {
			var wrapped struct {
				Desktop DesktopStatus `json:"desktop"`
				Data    DesktopStatus `json:"data"`
			}
			if wrappedErr := json.Unmarshal(raw, &wrapped); wrappedErr != nil && err != nil {
				return DesktopStatus{}, fmt.Errorf("unrecognized desktop startup response: %w", err)
			}
			if wrapped.Desktop.Running || wrapped.Desktop.Installed {
				status = wrapped.Desktop
			} else if wrapped.Data.Running || wrapped.Data.Installed {
				status = wrapped.Data
			}
		}
	}
	status.Reported = status.Width > 0 && status.Height > 0
	return status, nil
}

// CreateDesktopStream creates a short-lived provider-hosted desktop link.
// The URL is a bearer credential and callers must keep it in memory only.
func (a *API) CreateDesktopStream(key, machineID string, viewOnly bool, ttlSeconds int) (DesktopStream, error) {
	if ttlSeconds < 60 || ttlSeconds > DesktopStreamTTLSeconds {
		return DesktopStream{}, fmt.Errorf("desktop link lifetime must be between 60 and %d seconds", DesktopStreamTTLSeconds)
	}
	var raw json.RawMessage
	body := struct {
		ViewOnly   bool `json:"viewOnly"`
		TTLSeconds int  `json:"ttlSeconds"`
	}{ViewOnly: viewOnly, TTLSeconds: ttlSeconds}
	path := "/machines/" + url.PathEscape(machineID) + "/desktop/stream"
	if err := a.request(key, http.MethodPost, path, body, "", &raw); err != nil {
		return DesktopStream{}, err
	}
	stream, err := decodeDesktopStreamResponse(raw)
	if err != nil {
		return DesktopStream{}, err
	}
	if err := validateProviderDesktopStream(stream); err != nil {
		return DesktopStream{}, err
	}
	return stream, nil
}

// decodeDesktopStreamResponse accepts the documented {url, expiresAt} response
// and common API envelope/field-name variants. The provider URL is a bearer
// credential: it is never included in parser or validation errors.
func decodeDesktopStreamResponse(raw []byte) (DesktopStream, error) {
	var root json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return DesktopStream{}, fmt.Errorf("unrecognized desktop stream response: %w", err)
	}
	queue := []json.RawMessage{root}
	fallbackExpiry := time.Time{}
	for depth := 0; len(queue) > 0 && depth < 8; depth++ {
		current := queue[0]
		queue = queue[1:]
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(current, &fields); err != nil || fields == nil {
			continue
		}
		fieldExpiry := desktopExpiryFromFields(fields)
		if fallbackExpiry.IsZero() && !fieldExpiry.IsZero() {
			fallbackExpiry = fieldExpiry
		}
		streamURL := desktopStringField(fields, "url", "streamUrl", "stream_url", "viewerUrl", "viewer_url", "href")
		if streamURL == "" {
			// Some envelope variants name the string value itself "stream".
			streamURL = desktopStringField(fields, "stream")
		}
		if streamURL != "" {
			expiresAt := fieldExpiry
			if expiresAt.IsZero() {
				expiresAt = fallbackExpiry
			}
			return DesktopStream{URL: strings.TrimSpace(streamURL), ExpiresAt: expiresAt.UTC()}, nil
		}
		for _, name := range []string{"data", "stream", "result", "desktop", "session"} {
			if nested, ok := fields[name]; ok && len(nested) > 0 && string(nested) != "null" {
				queue = append(queue, nested)
			}
		}
	}
	return DesktopStream{}, errors.New("InstaBox desktop stream response did not contain a URL")
}

func desktopExpiryFromFields(fields map[string]json.RawMessage) time.Time {
	for _, name := range []string{"expiresAt", "expires_at", "expiry", "expiration", "expires"} {
		if value, ok := fields[name]; ok {
			if parsed, err := parseDesktopExpiry(value); err == nil && !parsed.IsZero() {
				return parsed.UTC()
			}
		}
	}
	for _, name := range []string{"expiresIn", "expires_in", "ttlSeconds", "ttl_seconds"} {
		if value, ok := fields[name]; ok {
			if seconds, err := parseDesktopSeconds(value); err == nil && seconds > 0 && seconds <= DesktopStreamTTLSeconds {
				return time.Now().UTC().Add(time.Duration(seconds) * time.Second)
			}
		}
	}
	return time.Time{}
}

func desktopStringField(fields map[string]json.RawMessage, names ...string) string {
	for _, name := range names {
		if raw, ok := fields[name]; ok {
			var value string
			if json.Unmarshal(raw, &value) == nil && strings.TrimSpace(value) != "" {
				return strings.TrimSpace(value)
			}
		}
	}
	return ""
}

func parseDesktopExpiry(raw json.RawMessage) (time.Time, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return time.Time{}, errors.New("missing expiry")
	}
	var textValue string
	if json.Unmarshal(raw, &textValue) == nil {
		textValue = strings.TrimSpace(textValue)
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, time.RFC1123, "2006-01-02 15:04:05Z07:00"} {
			if parsed, err := time.Parse(layout, textValue); err == nil {
				return parsed.UTC(), nil
			}
		}
		if value, err := strconv.ParseFloat(textValue, 64); err == nil {
			return desktopUnixTime(value)
		}
		return time.Time{}, errors.New("unsupported expiry format")
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		return time.Time{}, errors.New("unsupported expiry format")
	}
	value, err := number.Float64()
	if err != nil {
		return time.Time{}, err
	}
	return desktopUnixTime(value)
}

func desktopUnixTime(value float64) (time.Time, error) {
	if value <= 0 || value > 1e15 {
		return time.Time{}, errors.New("expiry timestamp out of range")
	}
	if value >= 1e12 { // Unix milliseconds.
		return time.UnixMilli(int64(value)).UTC(), nil
	}
	seconds := int64(value)
	nanos := int64((value - float64(seconds)) * float64(time.Second))
	return time.Unix(seconds, nanos).UTC(), nil
}

func parseDesktopSeconds(raw json.RawMessage) (int64, error) {
	var textValue string
	if json.Unmarshal(raw, &textValue) == nil {
		return strconv.ParseInt(strings.TrimSpace(textValue), 10, 64)
	}
	var number json.Number
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&number); err != nil {
		return 0, err
	}
	return number.Int64()
}

func validateProviderDesktopStream(stream DesktopStream) error {
	if len(stream.URL) > 8192 {
		return errors.New("InstaBox desktop stream URL exceeded the supported length")
	}
	u, err := url.Parse(strings.TrimSpace(stream.URL))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return errors.New("InstaBox desktop stream URL is invalid or does not use HTTPS")
	}
	if stream.ExpiresAt.IsZero() {
		return errors.New("InstaBox desktop stream response did not include a valid expiry")
	}
	if !stream.ExpiresAt.After(time.Now().UTC()) {
		return errors.New("InstaBox desktop stream URL was already expired when received")
	}
	return nil
}

// RevokeDesktopStreams revokes every outstanding desktop sharing URL for a VPS.
func (a *API) RevokeDesktopStreams(key, machineID string) error {
	path := "/machines/" + url.PathEscape(machineID) + "/desktop/stream"
	return a.request(key, http.MethodDelete, path, nil, "", nil)
}

// ExecResult is the bounded result of a command executed by InstaBox in a
// running machine. The command endpoint runs cmd through bash -lc.
type ExecResult struct {
	Stdout    string
	Stderr    string
	ExitCode  int
	TimedOut  bool
	Truncated bool
}

// RunCommand invokes the documented machine exec endpoint. It does not treat a
// non-zero process exit as an HTTP/API failure; callers can inspect ExitCode.
func (a *API) RunCommand(key, machineID, command string, timeoutSeconds int) (ExecResult, error) {
	command = strings.TrimSpace(command)
	if strings.TrimSpace(key) == "" || strings.TrimSpace(machineID) == "" || command == "" {
		return ExecResult{}, errors.New("machine, workspace credential and command are required")
	}
	if len(command) > 16*1024 {
		return ExecResult{}, errors.New("machine command exceeds the 16 KiB safety limit")
	}
	if timeoutSeconds < 1 || timeoutSeconds > 60 {
		return ExecResult{}, errors.New("machine command timeout must be between 1 and 60 seconds")
	}
	body := struct {
		Cmd            string `json:"cmd"`
		TimeoutSeconds int    `json:"timeoutSeconds"`
	}{Cmd: command, TimeoutSeconds: timeoutSeconds}
	var raw json.RawMessage
	path := "/machines/" + url.PathEscape(machineID) + "/exec"
	if err := a.request(key, http.MethodPost, path, body, "", &raw); err != nil {
		return ExecResult{}, err
	}
	type response struct {
		Stdout    string    `json:"stdout"`
		Stderr    string    `json:"stderr"`
		ExitCode  *int      `json:"exitCode"`
		TimedOut  bool      `json:"timedOut"`
		Truncated bool      `json:"truncated"`
		Data      *response `json:"data"`
		Result    *response `json:"result"`
	}
	var payload response
	if err := json.Unmarshal(raw, &payload); err != nil {
		return ExecResult{}, fmt.Errorf("unrecognized machine command response: %w", err)
	}
	if payload.ExitCode == nil && payload.Data != nil {
		payload = *payload.Data
	}
	if payload.ExitCode == nil && payload.Result != nil {
		payload = *payload.Result
	}
	if payload.ExitCode == nil {
		return ExecResult{}, errors.New("machine command response omitted exitCode")
	}
	return ExecResult{
		Stdout: payload.Stdout, Stderr: payload.Stderr, ExitCode: *payload.ExitCode,
		TimedOut: payload.TimedOut, Truncated: payload.Truncated,
	}, nil
}

var xrandrActiveModePattern = regexp.MustCompile(`(?m)^__INSTA_XRANDR_CURRENT__=(\d+)x(\d+)$`)

// ResizeDesktop changes the active RandR output mode on InstaBox's Xvnc
// display :1. Changing only the root framebuffer with `xrandr --fb` can leave
// the VNC output itself at its old mode, producing a small desktop surrounded
// by black space. Select the requested mode on the connected VNC output and
// verify that output's active mode, not merely "Screen 0: current".
func (a *API) ResizeDesktop(key, machineID string, width, height int) (DesktopStatus, error) {
	if width < DesktopMinWidth || width > DesktopMaxWidth || height < DesktopMinHeight || height > DesktopMaxHeight {
		return DesktopStatus{}, fmt.Errorf("desktop dimensions must be between %d×%d and %d×%d pixels", DesktopMinWidth, DesktopMaxWidth, DesktopMinHeight, DesktopMaxHeight)
	}
	command := fmt.Sprintf(`set -eu
export DISPLAY=:1
requested=%dx%d
initial="$(xrandr --query 2>&1)" || {
  printf 'Could not query XRandR on display :1: %%s\n' "$initial" >&2
  exit 10
}
output="$(printf '%%s\n' "$initial" | awk '$2 == "connected" { print $1; exit }')"
if [ -z "$output" ]; then
  printf 'No connected XRandR output was found on display :1.\n%%s\n' "$initial" >&2
  exit 11
fi
if ! printf '%%s\n' "$initial" | awk -v output="$output" -v mode="$requested" '
  /^[^[:space:]]/ {
    if (inside) inside=0
    if ($1 == output && $2 == "connected") { inside=1; next }
  }
  inside && $1 == mode { found=1 }
  END { exit !found }
'; then
  printf 'Requested mode %%s is not available on connected output %%s. XRandR reported:\n%%s\n' "$requested" "$output" "$initial" >&2
  exit 12
fi
if xrandr --output "$output" --mode "$requested" --pos 0x0; then
  resize_rc=0
else
  resize_rc=$?
fi
after="$(xrandr --query 2>&1)" || {
  printf 'Could not verify the active XRandR mode: %%s\n' "$after" >&2
  exit 13
}
current="$(printf '%%s\n' "$after" | awk -v output="$output" '$1 == output && $2 == "connected" {
  for (i=3; i<=NF; i++) if ($i ~ /^[0-9]+x[0-9]+[+-]/) { print $i; exit }
}')"
current="${current%%%%+*}"
if [ -n "$current" ]; then
  printf '__INSTA_XRANDR_OUTPUT__=%%s\n' "$output"
  printf '__INSTA_XRANDR_CURRENT__=%%s\n' "$current"
fi
if [ "$resize_rc" -ne 0 ]; then
  printf 'XRandR could not activate mode %%s on output %%s.\n' "$requested" "$output" >&2
  exit "$resize_rc"
fi
if [ "$current" != "$requested" ]; then
  printf 'XRandR output %%s remains at %%s instead of %%s.\n' "$output" "${current:-unknown}" "$requested" >&2
  exit 14
fi`, width, height)
	result, err := a.RunCommand(key, machineID, command, 20)
	if err != nil {
		return DesktopStatus{}, fmt.Errorf("could not request the remote display resize: %w", err)
	}
	match := xrandrActiveModePattern.FindStringSubmatch(result.Stdout)
	actual := DesktopStatus{Installed: true, Running: true}
	if len(match) == 3 {
		actual.Width, _ = strconv.Atoi(match[1])
		actual.Height, _ = strconv.Atoi(match[2])
		actual.Reported = actual.Width > 0 && actual.Height > 0
	}
	if result.TimedOut {
		return actual, errors.New("remote display resize timed out")
	}
	if result.Truncated {
		return actual, errors.New("remote display resize output was truncated; resolution could not be verified")
	}
	if result.ExitCode != 0 {
		detail := strings.TrimSpace(result.Stderr)
		if detail == "" {
			detail = strings.TrimSpace(result.Stdout)
		}
		if len(detail) > 500 {
			detail = detail[:500]
		}
		if detail == "" {
			detail = fmt.Sprintf("XRandR exited with code %d", result.ExitCode)
		}
		return actual, fmt.Errorf("remote display resize failed: %s", detail)
	}
	if !actual.Reported {
		return actual, errors.New("XRandR completed but did not report the active connected output mode")
	}
	if actual.Width != width || actual.Height != height {
		return actual, fmt.Errorf("remote display output remained at %d×%d instead of %d×%d", actual.Width, actual.Height, width, height)
	}
	return actual, nil
}

func (a *API) CreateSSHConnection(key, machineID, publicKey, idem string) (SSHConnection, error) {
	if strings.TrimSpace(publicKey) == "" || strings.TrimSpace(idem) == "" {
		return SSHConnection{}, fmt.Errorf("SSH public key and idempotency key are required")
	}
	var raw json.RawMessage
	path := "/machines/" + url.PathEscape(machineID) + "/connections"
	request := struct {
		PublicKey  string `json:"publicKey"`
		TTLSeconds int    `json:"ttlSeconds"`
	}{PublicKey: strings.TrimSpace(publicKey), TTLSeconds: SSHCertificateTTLSeconds}
	if err := a.request(key, http.MethodPost, path, request, idem, &raw); err != nil {
		return SSHConnection{}, err
	}
	var conn SSHConnection
	if err := json.Unmarshal(raw, &conn); err != nil {
		return conn, fmt.Errorf("unrecognized SSH connection response: %w", err)
	}
	if conn.ID == "" {
		var wrapped struct {
			Connection SSHConnection `json:"connection"`
			Data       SSHConnection `json:"data"`
		}
		_ = json.Unmarshal(raw, &wrapped)
		if wrapped.Connection.ID != "" {
			conn = wrapped.Connection
		} else if wrapped.Data.ID != "" {
			conn = wrapped.Data
		}
	}
	if conn.ID == "" || conn.MachineID != machineID || conn.Transport != "ssh" || conn.Host == "" || conn.Port < 1 || conn.Port > 65535 || conn.Username == "" || conn.Certificate == "" || conn.ExpiresAt.IsZero() {
		return SSHConnection{}, fmt.Errorf("SSH connection response omitted or mismatched required machine, transport, gateway, certificate or expiry fields")
	}
	if conn.HostTrust.Type != "ca" || conn.HostTrust.PublicKey == "" || len(conn.HostTrust.Principals) == 0 {
		return SSHConnection{}, fmt.Errorf("SSH connection response omitted valid host CA trust information")
	}
	if !strings.Contains(conn.Certificate, "ssh-ed25519-cert-v01@openssh.com ") {
		return SSHConnection{}, fmt.Errorf("provider returned an unsupported SSH certificate format")
	}
	return conn, nil
}

// Metrics returns provider-reported resource samples for one machine. The
// endpoint is read-only and does not wake a paused machine.

// Usage returns account/workspace usage and limits for the API key that owns it.
func (a *API) Usage(key string) (json.RawMessage, error) {
	var raw json.RawMessage
	if err := a.request(key, http.MethodGet, "/usage", nil, "", &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || !json.Valid(raw) {
		return nil, fmt.Errorf("provider returned an empty or invalid workspace usage response")
	}
	return raw, nil
}

func (a *API) Metrics(key, machineID string, since time.Time) (json.RawMessage, error) {
	return a.MetricsContext(context.Background(), key, machineID, since)
}

func (a *API) MetricsContext(ctx context.Context, key, machineID string, since time.Time) (json.RawMessage, error) {
	q := url.Values{}
	if !since.IsZero() {
		q.Set("since", since.UTC().Format(time.RFC3339))
	}
	path := "/machines/" + url.PathEscape(machineID) + "/metrics"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var raw json.RawMessage
	if err := a.requestWithContext(ctx, key, http.MethodGet, path, nil, "", &raw); err != nil {
		return nil, err
	}
	if len(raw) == 0 || !json.Valid(raw) {
		return nil, fmt.Errorf("provider returned an empty or invalid metrics response")
	}
	return raw, nil
}

func Normalize(s string) string {
	switch strings.ToUpper(s) {
	case "RUNNING":
		return "RUNNING"
	case "PAUSED", "SUSPENDED":
		return "PAUSED"
	case "SUSPENDING", "PAUSING":
		return "PAUSING"
	case "RESUMING":
		return "RESUMING"
	case "STARTING", "CREATING":
		return "STARTING"
	case "STOPPING":
		return "STOPPING"
	case "STOPPED":
		return "STOPPED"
	case "FAILED", "ERROR":
		return "FAILED"
	case "DELETING", "DELETED":
		return "UNKNOWN"
	default:
		return "UNKNOWN"
	}
}
