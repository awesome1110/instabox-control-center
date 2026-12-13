package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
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

// SSHConnection is a short-lived SSH certificate issued for a machine and public key.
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
	safeRead := method == http.MethodGet || method == http.MethodHead
	for attempt := 0; ; attempt++ {
		if until := a.RateLimitUntil(key); until.After(time.Now().UTC()) {
			remaining := time.Until(until)
			if !safeRead || remaining > 2*time.Second || attempt >= 2 {
				return &APIError{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "workspace rate limit is active", RetryAfter: remaining}
			}
			time.Sleep(remaining)
		}
		err := a.requestOnce(client, key, method, path, body, idem, out)
		if err == nil {
			a.clearRateLimit(key)
			return nil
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
				time.Sleep(delay)
				continue
			}
			return ae
		}
		if safeRead && attempt < 2 && strings.Contains(err.Error(), "network/TLS error") {
			delay := 250*time.Millisecond*time.Duration(1<<attempt) + time.Duration(rand.Intn(250))*time.Millisecond
			time.Sleep(delay)
			continue
		}
		return err
	}
}

func (a *API) requestOnce(client *http.Client, key, method, path string, body any, idem string, out any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("could not encode API request")
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, a.base+path, reader)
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

// CreateSSHConnection requests a short-lived SSH user certificate using the
// selected workspace's API key. It never uses the global InstaBox CLI session.
func (a *API) CreateSSHConnection(key, machineID, publicKey, idem string) (SSHConnection, error) {
	if strings.TrimSpace(publicKey) == "" || strings.TrimSpace(idem) == "" {
		return SSHConnection{}, fmt.Errorf("SSH public key and idempotency key are required")
	}
	var raw json.RawMessage
	path := "/machines/" + url.PathEscape(machineID) + "/connections"
	if err := a.request(key, http.MethodPost, path, map[string]string{"publicKey": strings.TrimSpace(publicKey)}, idem, &raw); err != nil {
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
	q := url.Values{}
	if !since.IsZero() {
		q.Set("since", since.UTC().Format(time.RFC3339))
	}
	path := "/machines/" + url.PathEscape(machineID) + "/metrics"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var raw json.RawMessage
	if err := a.request(key, http.MethodGet, path, nil, "", &raw); err != nil {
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
