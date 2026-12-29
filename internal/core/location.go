package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/filetransfer"
)

const (
	locationRefresh = 24 * time.Hour
	locationRetry   = 30 * time.Minute
	// The machine asks ipwho.is where its own public IP is. Nothing about the
	// account, the machine name or the API key is sent; the service only sees
	// the machine's public IP address, which any website it visits would see.
	locationCommand = `U='https://ipwho.is/?fields=success,message,city,region,country_code'; ` +
		`curl -fsS --max-time 10 "$U" 2>/dev/null || wget -qO- -T 10 "$U" 2>/dev/null`
)

// parseLocation turns the lookup reply into a short label such as "Ashburn, US".
func parseLocation(out string) (string, error) {
	var r struct {
		Success     bool   `json:"success"`
		Message     string `json:"message"`
		City        string `json:"city"`
		Region      string `json:"region"`
		CountryCode string `json:"country_code"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &r); err != nil {
		return "", errors.New("the location service returned an unreadable reply")
	}
	if !r.Success {
		if r.Message == "" {
			r.Message = "lookup failed"
		}
		return "", errors.New(r.Message)
	}
	var parts []string
	for _, p := range []string{r.City, r.Region} {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
			break
		}
	}
	if cc := strings.TrimSpace(r.CountryCode); cc != "" {
		parts = append(parts, cc)
	}
	if len(parts) == 0 {
		return "", errors.New("the location service had no result")
	}
	label := strings.Join(parts, ", ")
	if len(label) > 60 {
		label = label[:60]
	}
	return label, nil
}

// lookupLocation asks the machine behind alias for its public location. It is a
// variable so tests never open real SSH connections.
var lookupLocation = func(alias string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	out, err := filetransfer.Client{Alias: alias}.Output(ctx, locationCommand, 4096)
	if err != nil {
		return "", err
	}
	return parseLocation(out)
}

func (e *Engine) refreshLocation(mid string) {
	defer e.wg.Done()
	e.mu.Lock()
	idx := machineIndex(&e.st, mid)
	alias := ""
	if idx >= 0 {
		alias = e.st.Machines[idx].SSHAlias
	}
	e.mu.Unlock()
	var label string
	var err error
	if alias == "" {
		err = errors.New("no SSH alias")
	} else {
		label, err = lookupLocation(alias)
	}
	now := time.Now().UTC()
	e.mu.Lock()
	delete(e.locBusy, mid)
	if err != nil {
		e.locRetryAt[mid] = now.Add(locationRetry)
	} else {
		delete(e.locRetryAt, mid)
		_ = e.change(func(s *State) error {
			if i := machineIndex(s, mid); i >= 0 {
				s.Machines[i].Location, s.Machines[i].LocationAt = label, now
			}
			return nil
		})
	}
	e.mu.Unlock()
}
