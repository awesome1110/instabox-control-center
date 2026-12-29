package sshconfig

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

var aliasPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)

func ValidateAlias(alias string) error {
	alias = strings.TrimSpace(alias)
	if !aliasPattern.MatchString(alias) || alias == "." || alias == ".." {
		return fmt.Errorf("SSH alias must start with a letter or number and contain only letters, numbers, dots, underscores or hyphens (maximum 63 characters)")
	}
	return nil
}

func SuggestAlias(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		valid := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-'
		if valid {
			b.WriteRune(r)
			lastDash = r == '-'
		} else if !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	v := strings.Trim(b.String(), "-._")
	if v == "" {
		return "myvps"
	}
	if len(v) > 63 {
		v = strings.Trim(v[:63], "-._")
	}
	if ValidateAlias(v) != nil {
		return "myvps"
	}
	return v
}

func marker(alias string) (string, string) {
	return "# BEGIN INSTABOX CONTROL CENTER SSH " + alias, "# END INSTABOX CONTROL CENTER SSH " + alias
}

func removeBlock(content, alias string) (string, error) {
	begin, end := marker(alias)
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	inside := false
	found := false
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == begin {
			if inside || found {
				return "", fmt.Errorf("SSH config contains duplicate managed blocks for alias %q", alias)
			}
			inside, found = true, true
			continue
		}
		if trim == end {
			if !inside {
				return "", fmt.Errorf("SSH config has an unmatched managed-block end marker for %q", alias)
			}
			inside = false
			continue
		}
		if !inside {
			out = append(out, line)
		}
	}
	if inside {
		return "", fmt.Errorf("SSH config has an incomplete managed block for %q; edit it manually before continuing", alias)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n"), nil
}

func aliasExists(content, alias string) bool {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 || !strings.EqualFold(f[0], "Host") {
			continue
		}
		for _, candidate := range f[1:] {
			if strings.EqualFold(candidate, alias) {
				return true
			}
		}
	}
	return false
}

// wildcardHostSection returns the first Host section whose patterns apply to
// alias. A managed, specific Host block must be inserted before generic Host *
// sections because OpenSSH uses the first obtained value for each option.
func wildcardHostSection(content, alias string) int {
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 2 || !strings.EqualFold(f[0], "Host") {
			continue
		}
		matched := false
		excluded := false
		for _, pattern := range f[1:] {
			negated := strings.HasPrefix(pattern, "!")
			candidate := strings.TrimPrefix(pattern, "!")
			ok, _ := path.Match(strings.ToLower(candidate), strings.ToLower(alias))
			if negated && ok {
				excluded = true
			}
			if !negated && ok {
				matched = true
			}
		}
		if matched && !excluded {
			return i
		}
	}
	return -1
}

// UpsertManaged preserves the user's SSH config and replaces only this app's
// marked block. Existing unmanaged Host aliases are never overwritten. The
// specific alias block is inserted before a matching wildcard Host section.
// fileMu serializes every read-modify-write of the SSH config and known_hosts
// files; several machines are configured concurrently.
var fileMu sync.Mutex

func UpsertManaged(path, alias, block string) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	if err := ValidateAlias(alias); err != nil {
		return err
	}
	if strings.TrimSpace(block) == "" || !strings.HasPrefix(strings.TrimSpace(block), "Host ") {
		return fmt.Errorf("refusing to write an empty or invalid SSH Host block")
	}
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read SSH config: %w", err)
	}
	content := string(old)
	content, err = removeBlock(content, alias)
	if err != nil {
		return err
	}
	if aliasExists(content, alias) {
		return fmt.Errorf("SSH alias %q already exists in an unmanaged section of %s; choose another alias or remove the existing Host entry", alias, path)
	}
	begin, end := marker(alias)
	managed := []string{begin}
	managed = append(managed, strings.Split(strings.TrimSpace(block), "\n")...)
	managed = append(managed, end)
	lines := []string{}
	if strings.TrimSpace(content) != "" {
		lines = strings.Split(strings.TrimRight(content, "\n"), "\n")
	}
	insertAt := wildcardHostSection(content, alias)
	if insertAt < 0 {
		insertAt = len(lines)
	}
	out := make([]string, 0, len(lines)+len(managed)+2)
	out = append(out, lines[:insertAt]...)
	if len(out) > 0 && out[len(out)-1] != "" {
		out = append(out, "")
	}
	out = append(out, managed...)
	if insertAt < len(lines) && len(out) > 0 {
		out = append(out, "")
	}
	out = append(out, lines[insertAt:]...)
	return writeAtomic(path, []byte(strings.TrimRight(strings.Join(out, "\n"), "\n")+"\n"))
}

func RemoveManaged(path, alias string) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	if err := ValidateAlias(alias); err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	content, err := removeBlock(string(old), alias)
	if err != nil {
		return err
	}
	if strings.TrimSpace(content) == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeAtomic(path, []byte(content+"\n"))
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".instabox-ssh-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err = tmp.Chmod(0600); err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace SSH config: %w", err)
	}
	ok = true
	return nil
}

func DefaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".ssh", "config")
}

var hostPattern = regexp.MustCompile(`^[A-Za-z0-9*?.!,_-]+$`)

// HostBlockFromConnection creates a strict OpenSSH block from the provider's
// documented connection response. Paths are quoted and escaped for OpenSSH.
func HostBlockFromConnection(alias, host string, port int, username, identityFile, certificateFile string) (string, error) {
	if err := ValidateAlias(alias); err != nil {
		return "", err
	}
	if strings.TrimSpace(host) == "" || strings.ContainsAny(host, " \t\r\n\"'") {
		return "", fmt.Errorf("provider returned an invalid SSH gateway hostname")
	}
	if port < 1 || port > 65535 {
		return "", fmt.Errorf("provider returned an invalid SSH gateway port")
	}
	if strings.TrimSpace(username) == "" || strings.ContainsAny(username, " \t\r\n\"'") {
		return "", fmt.Errorf("provider returned an invalid SSH username")
	}
	if strings.TrimSpace(identityFile) == "" || strings.TrimSpace(certificateFile) == "" || strings.ContainsAny(identityFile+certificateFile, "\r\n\x00") {
		return "", fmt.Errorf("provider SSH key paths are invalid")
	}
	quote := func(v string) string {
		v = strings.ReplaceAll(v, `\`, `/`)
		v = strings.ReplaceAll(v, `"`, `\"`)
		return `"` + v + `"`
	}
	block := fmt.Sprintf("Host %s\n  HostName %s\n  HostKeyAlias %s\n  Port %d\n  User %s\n  IdentityFile %s\n  CertificateFile %s\n  IdentitiesOnly yes\n  PreferredAuthentications publickey\n  StrictHostKeyChecking yes", alias, host, host, port, username, quote(identityFile), quote(certificateFile))
	return block, nil
}

func hostTrustMarker(alias string) (string, string) {
	return "# BEGIN INSTABOX CONTROL CENTER HOST CA " + alias, "# END INSTABOX CONTROL CENTER HOST CA " + alias
}

// UpsertHostCA adds the provider host CA trust under an alias-specific managed
// block. It preserves all user-managed known_hosts entries.
func UpsertHostCA(path, alias string, principals []string, publicKey string) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	if err := ValidateAlias(alias); err != nil {
		return err
	}
	fields := strings.Fields(strings.TrimSpace(publicKey))
	if len(fields) < 2 || len(fields) > 3 || !strings.HasPrefix(fields[0], "ssh-") {
		return fmt.Errorf("provider returned an invalid SSH host CA public key")
	}
	if strings.ContainsAny(fields[1], " \t\r\n") {
		return fmt.Errorf("provider returned an invalid SSH host CA key encoding")
	}
	valid := make([]string, 0, len(principals))
	seen := map[string]bool{}
	for _, principal := range principals {
		principal = strings.TrimSpace(principal)
		if principal == "" || !hostPattern.MatchString(principal) {
			return fmt.Errorf("provider returned an invalid SSH host CA principal")
		}
		if !seen[principal] {
			seen[principal] = true
			valid = append(valid, principal)
		}
	}
	if len(valid) == 0 {
		return fmt.Errorf("provider returned no SSH host CA principals")
	}
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read known_hosts: %w", err)
	}
	content, err := removeHostTrustBlock(string(old), alias)
	if err != nil {
		return err
	}
	begin, end := hostTrustMarker(alias)
	line := "@cert-authority " + strings.Join(valid, ",") + " " + fields[0] + " " + fields[1]
	if len(fields) == 3 {
		line += " " + fields[2]
	}
	block := strings.Join([]string{begin, line, end}, "\n")
	if strings.TrimSpace(content) != "" {
		content = strings.TrimRight(content, "\n") + "\n"
	}
	return writeAtomic(path, []byte(content+block+"\n"))
}

func RemoveHostCA(path, alias string) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	if err := ValidateAlias(alias); err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	content, err := removeHostTrustBlock(string(old), alias)
	if err != nil {
		return err
	}
	if strings.TrimSpace(content) == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeAtomic(path, []byte(strings.TrimRight(content, "\n")+"\n"))
}

func removeHostTrustBlock(content, alias string) (string, error) {
	begin, end := hostTrustMarker(alias)
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	inside, found := false, false
	for _, line := range lines {
		switch strings.TrimSpace(line) {
		case begin:
			if inside || found {
				return "", fmt.Errorf("known_hosts contains duplicate managed host CA blocks for %q", alias)
			}
			inside, found = true, true
			continue
		case end:
			if !inside {
				return "", fmt.Errorf("known_hosts has an unmatched host CA end marker for %q", alias)
			}
			inside = false
			continue
		}
		if !inside {
			out = append(out, line)
		}
	}
	if inside {
		return "", fmt.Errorf("known_hosts has an incomplete managed host CA block for %q", alias)
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n"), nil
}

// ReadHostCA returns the principals and public key of the managed host CA
// entry for alias, so the same gateway trust can be reused without asking the
// provider again.
func ReadHostCA(path, alias string) (principals []string, publicKey string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	begin, end := hostTrustMarker(alias)
	text := string(data)
	i := strings.Index(text, begin)
	if i < 0 {
		return nil, "", fmt.Errorf("no host CA entry for %s", alias)
	}
	rest := text[i+len(begin):]
	if j := strings.Index(rest, end); j >= 0 {
		rest = rest[:j]
	}
	for _, line := range strings.Split(rest, "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) >= 3 && f[0] == "@cert-authority" {
			return strings.Split(f[1], ","), strings.Join(f[2:], " "), nil
		}
	}
	return nil, "", fmt.Errorf("host CA entry for %s is unreadable", alias)
}
