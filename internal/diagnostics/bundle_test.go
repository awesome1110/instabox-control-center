package diagnostics

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"instabox.local/controlcenter/internal/core"
)

func TestRedactSecrets(t *testing.T) {
	in := "Authorization: Bearer abcdef API_KEY=secret123\n-----BEGIN OPENSSH PRIVATE KEY-----\nsecret\n-----END OPENSSH PRIVATE KEY----- https://host/path?token=secret"
	out := Redact(in)
	for _, forbidden := range []string{"abcdef", "secret123", "-----BEGIN OPENSSH", "?token=secret"} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("secret not redacted: %q in %q", forbidden, out)
		}
	}
}

func TestBuildDiagnosticsDoesNotContainCredentialsOrRawMachineIDs(t *testing.T) {
	now := time.Now().UTC()
	s := core.State{
		Accounts:   []core.Account{{ID: "account-secret-id", Name: "Production", Health: "Connected", Enabled: true}},
		Machines:   []core.Machine{{ID: "account-secret-id/machine-secret", Account: "account-secret-id", Name: "db-prod", State: "RUNNING", SSHAlias: "prod-db", Seen: now}},
		Operations: []core.Operation{{ID: "op-1", AccountID: "account-secret-id", MachineID: "account-secret-id/machine-secret", Action: "Pause", State: "FAILED", Error: "API_KEY=secret-value"}},
		Events:     []core.Event{{At: now, Machine: "db-prod", Action: "API request", Result: "Bearer supersecret"}},
	}
	b, err := Build(s, now, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, forbidden := range []string{"account-secret-id", "machine-secret", "secret-value", "supersecret"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("diagnostic leaked %q: %s", forbidden, text)
		}
	}
	var parsed Bundle
	if err := json.Unmarshal(b, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Counts.Accounts != 1 || parsed.Counts.Machines != 1 || parsed.Counts.Operations != 1 {
		t.Fatalf("bad counts: %+v", parsed.Counts)
	}
}
