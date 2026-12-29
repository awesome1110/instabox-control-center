package sshdiag

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/sshconfig"
)

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"` // PASS, WARN, FAIL, INFO
	Detail string `json:"detail"`
}

type Report struct {
	Alias       string    `json:"alias"`
	Host        string    `json:"host,omitempty"`
	User        string    `json:"user,omitempty"`
	Port        int       `json:"port,omitempty"`
	Checks      []Check   `json:"checks"`
	GeneratedAt time.Time `json:"generatedAt"`
}

type ConnectionResult struct {
	Alias     string        `json:"alias"`
	Success   bool          `json:"success"`
	Message   string        `json:"message"`
	Duration  time.Duration `json:"duration"`
	CheckedAt time.Time     `json:"checkedAt"`
}

func FindOpenSSH(tool string) (string, error) {
	if tool != "ssh" && tool != "ssh-keygen" {
		return "", fmt.Errorf("unsupported OpenSSH tool")
	}
	if path, err := exec.LookPath(tool); err == nil {
		return path, nil
	}
	root := os.Getenv("WINDIR")
	if root != "" {
		path := filepath.Join(root, "System32", "OpenSSH", tool+".exe")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s.exe was not found on PATH or in the Windows OpenSSH directory", tool)
}

func add(r *Report, name, status, detail string) {
	r.Checks = append(r.Checks, Check{Name: name, Status: status, Detail: detail})
}

func parseSSHConfigOutput(raw string) map[string][]string {
	out := map[string][]string{}
	for _, line := range strings.Split(raw, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		value := strings.Join(fields[1:], " ")
		out[key] = append(out[key], value)
	}
	return out
}

func first(m map[string][]string, key string) string {
	if len(m[key]) == 0 {
		return ""
	}
	return strings.TrimSpace(m[key][0])
}

func expandPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.EqualFold(value, "none") {
		return ""
	}
	home, _ := os.UserHomeDir()
	if strings.HasPrefix(value, "~/") || strings.HasPrefix(value, `~\`) {
		value = filepath.Join(home, value[2:])
	}
	value = os.ExpandEnv(value)
	return filepath.Clean(value)
}

// Run performs non-destructive local SSH checks. It does not initiate an SSH login.
func Run(ctx context.Context, alias, configPath string) Report {
	r := Report{Alias: alias, GeneratedAt: time.Now().UTC()}
	if strings.TrimSpace(alias) == "" {
		add(&r, "Alias", "FAIL", "No SSH alias is configured")
		return r
	}
	sshPath, err := FindOpenSSH("ssh")
	if err != nil {
		add(&r, "OpenSSH client", "FAIL", err.Error())
		return r
	}
	add(&r, "OpenSSH client", "PASS", "Found "+sshPath)
	keygenPath, keygenErr := FindOpenSSH("ssh-keygen")
	if keygenErr != nil {
		add(&r, "ssh-keygen", "WARN", "ssh-keygen.exe was not found; certificate inspection is unavailable")
	} else {
		add(&r, "ssh-keygen", "PASS", "Found "+keygenPath)
	}
	if configPath == "" {
		add(&r, "SSH config", "FAIL", "Could not determine the current user's OpenSSH config path")
		return r
	}
	if _, err := os.Stat(configPath); err != nil {
		add(&r, "SSH config", "FAIL", "Config file is missing or unreadable: "+err.Error())
		return r
	}
	add(&r, "SSH config", "PASS", "Config file exists")
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, sshPath, "-G", "-F", configPath, alias)
	out, err := cmd.Output()
	if err != nil {
		add(&r, "Alias resolution", "FAIL", "OpenSSH could not resolve this alias: "+safeError(err))
		return r
	}
	values := parseSSHConfigOutput(string(out))
	r.Host = first(values, "hostname")
	r.User = first(values, "user")
	r.Port, _ = strconv.Atoi(first(values, "port"))
	if r.Port == 0 {
		r.Port = 22
	}
	if r.Host == "" || r.Host == "none" {
		add(&r, "Alias resolution", "FAIL", "Resolved HostName is empty")
	} else {
		add(&r, "Alias resolution", "PASS", fmt.Sprintf("%s@%s:%d", r.User, r.Host, r.Port))
	}
	identity := first(values, "identityfile")
	if identity == "" {
		add(&r, "SSH identity", "WARN", "OpenSSH did not return an IdentityFile")
	} else if _, err := os.Stat(expandPath(identity)); err != nil {
		add(&r, "SSH identity", "FAIL", "Identity file is missing: "+expandPath(identity))
	} else {
		add(&r, "SSH identity", "PASS", "Private key file exists; contents were not read")
	}
	cert := first(values, "certificatefile")
	if cert == "" || strings.EqualFold(cert, "none") {
		add(&r, "SSH certificate", "FAIL", "No CertificateFile is configured for this alias")
	} else if _, err := os.Stat(expandPath(cert)); err != nil {
		add(&r, "SSH certificate", "FAIL", "Certificate file is missing: "+expandPath(cert))
	} else if keygenErr != nil {
		add(&r, "SSH certificate", "WARN", "Certificate file exists; install ssh-keygen to inspect its validity")
	} else {
		certCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		certOut, certErr := exec.CommandContext(certCtx, keygenPath, "-L", "-f", expandPath(cert)).CombinedOutput()
		cancel()
		if certErr != nil {
			add(&r, "SSH certificate", "FAIL", "OpenSSH could not inspect the certificate: "+safeError(certErr))
		} else if expiry, ok := parseCertificateExpiry(string(certOut)); !ok {
			add(&r, "SSH certificate", "WARN", "Certificate parsed, but its expiry could not be interpreted")
		} else if !expiry.After(time.Now()) {
			add(&r, "SSH certificate", "FAIL", "Certificate is expired at "+expiry.Local().Format("2006-01-02 15:04:05 MST"))
		} else if expiry.Sub(time.Now()) <= 24*time.Hour {
			add(&r, "SSH certificate", "WARN", "Certificate expires at "+expiry.Local().Format("2006-01-02 15:04:05 MST"))
		} else {
			add(&r, "SSH certificate", "PASS", "Certificate is valid until "+expiry.Local().Format("2006-01-02 15:04:05 MST"))
		}
	}
	if r.Host != "" && r.Host != "none" {
		lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		ips, dnsErr := net.DefaultResolver.LookupHost(lookupCtx, r.Host)
		cancel()
		if dnsErr != nil {
			add(&r, "Gateway DNS", "FAIL", "Gateway hostname did not resolve: "+safeError(dnsErr))
		} else {
			add(&r, "Gateway DNS", "PASS", fmt.Sprintf("Resolved to %d address(es)", len(ips)))
		}
		if dnsErr == nil {
			dialCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			conn, dialErr := (&net.Dialer{}).DialContext(dialCtx, "tcp", net.JoinHostPort(r.Host, strconv.Itoa(r.Port)))
			cancel()
			if dialErr != nil {
				add(&r, "Gateway TCP", "WARN", "Could not establish a TCP connection: "+safeError(dialErr))
			} else {
				conn.Close()
				add(&r, "Gateway TCP", "PASS", "Gateway TCP port is reachable")
			}
		}
	}
	known := first(values, "userknownhostsfile")
	if known == "" {
		add(&r, "Known-hosts file", "INFO", "OpenSSH did not report a user known-hosts path")
	} else {
		paths := strings.Fields(known)
		found := false
		for _, path := range paths {
			if _, err := os.Stat(expandPath(path)); err == nil {
				found = true
				break
			}
		}
		if found {
			add(&r, "Known-hosts file", "PASS", "At least one configured known-hosts file exists")
		} else {
			add(&r, "Known-hosts file", "WARN", "Configured known-hosts files are not present yet")
		}
	}
	return r
}

// TestConnection makes one non-interactive SSH handshake using the selected alias.
// It respects the user's host-key policy, disables password prompts, allocates no PTY,
// sends no remote command and closes stdin immediately after authentication. No VPS
// lifecycle or configuration API is called by this check.
func TestConnection(ctx context.Context, alias, configPath string) ConnectionResult {
	started := time.Now()
	result := ConnectionResult{Alias: strings.TrimSpace(alias), CheckedAt: started.UTC()}
	finish := func(success bool, message string) ConnectionResult {
		result.Success = success
		result.Message = sanitizeConnectionOutput(message)
		result.Duration = time.Since(started)
		return result
	}
	if result.Alias == "" {
		return finish(false, "No SSH alias is configured.")
	}
	if err := sshconfig.ValidateAlias(result.Alias); err != nil {
		return finish(false, err.Error())
	}
	if configPath == "" {
		return finish(false, "Could not determine the OpenSSH config path.")
	}
	if _, err := os.Stat(configPath); err != nil {
		return finish(false, "SSH config is missing or unreadable: "+err.Error())
	}
	sshPath, err := FindOpenSSH("ssh")
	if err != nil {
		return finish(false, err.Error())
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, sshPath,
		"-F", configPath,
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=8",
		"-o", "ConnectionAttempts=1",
		"-o", "ControlMaster=no",
		"-o", "ControlPath=none",
		"-T", result.Alias,
	)
	// A closed stdin lets the remote non-interactive shell exit immediately once
	// authentication succeeds. No command is sent to the remote host.
	cmd.Stdin = strings.NewReader("")
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		detail := strings.TrimSpace(string(output))
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			detail = "SSH handshake timed out. Check gateway reachability and connection latency."
		} else if detail == "" {
			detail = runErr.Error()
		}
		return finish(false, "SSH handshake failed: "+detail)
	}
	return finish(true, "SSH authentication and handshake succeeded. The non-interactive session was closed immediately.")
}

func sanitizeConnectionOutput(value string) string {
	value = strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(value, "\r", " "), "\n", " ")), " ")
	runes := []rune(value)
	if len(runes) > 360 {
		value = string(runes[:357]) + "..."
	}
	return value
}

func parseCertificateExpiry(output string) (time.Time, bool) {
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Valid:") {
			continue
		}
		parts := strings.SplitN(strings.TrimSpace(strings.TrimPrefix(line, "Valid:")), " to ", 2)
		if len(parts) != 2 {
			return time.Time{}, false
		}
		value := strings.TrimSpace(parts[1])
		if parsed, err := time.Parse(time.RFC3339, value); err == nil {
			return parsed, true
		}
		for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02 15:04:05"} {
			if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
				return parsed, true
			}
		}
		return time.Time{}, false
	}
	return time.Time{}, false
}

func safeError(err error) string {
	if err == nil {
		return ""
	}
	v := strings.ReplaceAll(err.Error(), "\n", " ")
	if len(v) > 240 {
		v = v[:240]
	}
	return v
}
