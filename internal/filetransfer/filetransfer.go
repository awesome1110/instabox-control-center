// Package filetransfer moves files between this computer and a VPS over the
// machine's managed OpenSSH alias. It streams through the ssh client (cat on the
// remote side), so it needs no scp/sftp subsystem, no temp files, and never
// handles credentials: authentication is the certificate already configured for
// the alias.
package filetransfer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"instabox.local/controlcenter/internal/sshconfig"
	"instabox.local/controlcenter/internal/sshdiag"
)

// Client addresses one VPS through its SSH alias.
type Client struct {
	Alias      string
	ConfigPath string
	SSHPath    string // optional; located automatically when empty
}

// Quote returns s as one POSIX shell word. A leading "~/" keeps meaning the
// remote home directory.
func Quote(s string) string {
	if s == "~" {
		return `"$HOME"`
	}
	if strings.HasPrefix(s, "~/") {
		return `"$HOME"/` + single(s[2:])
	}
	return single(s)
}

func single(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func validRemote(p string) error {
	if strings.TrimSpace(p) == "" {
		return errors.New("enter a remote path")
	}
	if len(p) > 4096 {
		return errors.New("remote path is too long")
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return errors.New("remote path contains a control character")
		}
	}
	return nil
}

// ValidName reports whether name is a plain file name safe to create remotely.
func ValidName(name string) error {
	if name == "" || name == "." || name == ".." || len(name) > 255 {
		return errors.New("invalid file name")
	}
	if strings.ContainsAny(name, `/\`) {
		return errors.New("file name must not contain a path separator")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("file name contains a control character")
		}
	}
	return nil
}

func (c Client) command(ctx context.Context, remote string) (*exec.Cmd, error) {
	if err := sshconfig.ValidateAlias(c.Alias); err != nil {
		return nil, errors.New("this VPS has no SSH alias yet; set one up under Connect > Aliases")
	}
	ssh := c.SSHPath
	if ssh == "" {
		p, err := sshdiag.FindOpenSSH("ssh")
		if err != nil {
			return nil, errors.New("Windows OpenSSH Client was not found")
		}
		ssh = p
	}
	cfg := c.ConfigPath
	if cfg == "" {
		cfg = sshconfig.DefaultConfigPath()
	}
	return exec.CommandContext(ctx, ssh, "-F", cfg, "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=20", c.Alias, remote), nil
}

func friendly(err error, stderr string) error {
	msg := strings.TrimSpace(stderr)
	if i := strings.LastIndex(msg, "\n"); i >= 0 && len(msg) > 300 {
		msg = strings.TrimSpace(msg[i:])
	}
	switch {
	case strings.Contains(msg, "Permission denied") || strings.Contains(msg, "expired"):
		return errors.New("SSH login was refused; refresh the certificate under Connect > Aliases")
	case strings.Contains(msg, "timed out") || strings.Contains(msg, "Could not resolve") || strings.Contains(msg, "Connection refused") || strings.Contains(msg, "closed by remote host"):
		return errors.New("could not reach the VPS; make sure it is running (" + firstLine(msg) + ")")
	case msg != "":
		return errors.New(firstLine(msg))
	}
	return err
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// Output runs a fixed remote command and returns at most limit bytes of stdout.
func (c Client) Output(ctx context.Context, remote string, limit int) (string, error) {
	cmd, err := c.command(ctx, remote)
	if err != nil {
		return "", err
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limitWriter{w: &out, n: limit}, &stderr
	if err = cmd.Run(); err != nil {
		return "", friendly(err, stderr.String())
	}
	return out.String(), nil
}

// plainWriter hides w's extra interfaces (io.ReaderFrom on *bytes.Buffer).
// With them, a live ssh.exe pipe on Windows never finished: the copy kept
// waiting and the transfer hung until its context expired. *os.File keeps
// its direct handle.
func plainWriter(w io.Writer) io.Writer {
	if f, ok := w.(*os.File); ok {
		return f
	}
	return struct{ io.Writer }{w}
}

type limitWriter struct {
	w *bytes.Buffer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if room := l.n - l.w.Len(); room > 0 {
		if len(p) > room {
			l.w.Write(p[:room])
		} else {
			l.w.Write(p)
		}
	}
	return len(p), nil
}

// Upload streams r into remoteDir/name on the VPS, creating remoteDir if needed.
func (c Client) Upload(ctx context.Context, remoteDir, name string, r io.Reader) error {
	if err := ValidName(name); err != nil {
		return err
	}
	if remoteDir = strings.TrimSpace(remoteDir); remoteDir == "" {
		remoteDir = "."
	}
	if err := validRemote(remoteDir); err != nil {
		return err
	}
	dir := Quote(remoteDir)
	cmd, err := c.command(ctx, "mkdir -p -- "+dir+" && cat > "+dir+"/"+single(name))
	if err != nil {
		return err
	}
	cmd.Stdin = r
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		return friendly(err, stderr.String())
	}
	return nil
}

// Exists reports whether remotePath is a regular file.
func (c Client) Exists(ctx context.Context, remotePath string) error {
	if err := validRemote(remotePath); err != nil {
		return err
	}
	cmd, err := c.command(ctx, "test -f "+Quote(remotePath)+" || { exit 3; }")
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 3 {
			return fmt.Errorf("%s is not a file on the VPS", remotePath)
		}
		return friendly(err, stderr.String())
	}
	return nil
}

// Download streams the remote file into w.
func (c Client) Download(ctx context.Context, remotePath string, w io.Writer) error {
	if err := validRemote(remotePath); err != nil {
		return err
	}
	cmd, err := c.command(ctx, "cat -- "+Quote(remotePath))
	if err != nil {
		return err
	}
	cmd.Stdout = plainWriter(w)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		return friendly(err, stderr.String())
	}
	return nil
}

// UploadFile uploads a local file or folder. Folders are sent whole (with
// their contents) as a tar stream.
func (c Client) UploadFile(ctx context.Context, remoteDir, local string) error {
	info, err := os.Stat(local)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	if info.IsDir() {
		return c.uploadDir(ctx, remoteDir, local)
	}
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	return c.Upload(ctx, remoteDir, filepath.Base(local), f)
}

func localTar() (string, error) {
	// Prefer the tar that ships with Windows; a tar from another toolkit
	// earlier in PATH may not understand Windows paths.
	if root := os.Getenv("SystemRoot"); root != "" {
		sys := filepath.Join(root, "System32", "tar.exe")
		if info, err := os.Stat(sys); err == nil && !info.IsDir() {
			return sys, nil
		}
	}
	p, err := exec.LookPath("tar")
	if err != nil {
		return "", errors.New("tar was not found on this computer (it ships with Windows 10 and later)")
	}
	return p, nil
}

// uploadDir streams "tar -c" of the local folder into "tar -x" on the VPS.
func (c Client) uploadDir(ctx context.Context, remoteDir, local string) error {
	if remoteDir = strings.TrimSpace(remoteDir); remoteDir == "" {
		remoteDir = "."
	}
	if err := validRemote(remoteDir); err != nil {
		return err
	}
	abs, err := filepath.Abs(local)
	if err != nil {
		return err
	}
	parent, name := filepath.Dir(abs), filepath.Base(abs)
	if err = ValidName(name); err != nil {
		return fmt.Errorf("cannot send the folder %q: %w", abs, err)
	}
	tarPath, err := localTar()
	if err != nil {
		return err
	}
	dir := Quote(remoteDir)
	ssh, err := c.command(ctx, "mkdir -p -- "+dir+" && tar -xf - -C "+dir)
	if err != nil {
		return err
	}
	pack := exec.CommandContext(ctx, tarPath, "-cf", "-", "--", name)
	pack.Dir = parent
	var packErr, sshErr bytes.Buffer
	pack.Stderr, ssh.Stderr = &packErr, &sshErr
	out, err := pack.StdoutPipe()
	if err != nil {
		return err
	}
	ssh.Stdin = out
	if err = pack.Start(); err != nil {
		return err
	}
	runErr := ssh.Run()
	packWait := pack.Wait()
	if runErr != nil {
		return friendly(runErr, sshErr.String())
	}
	if packWait != nil {
		return friendly(packWait, packErr.String())
	}
	return nil
}

// Kind reports whether a remote path is a "file" or a "dir".
func (c Client) Kind(ctx context.Context, remotePath string) (string, error) {
	if err := validRemote(remotePath); err != nil {
		return "", err
	}
	q := Quote(remotePath)
	cmd, err := c.command(ctx, "if test -d "+q+"; then echo dir; elif test -f "+q+"; then echo file; else echo none; fi")
	if err != nil {
		return "", err
	}
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = plainWriter(&out), &stderr
	if err = cmd.Run(); err != nil {
		return "", friendly(err, stderr.String())
	}
	switch k := strings.TrimSpace(out.String()); k {
	case "file", "dir":
		return k, nil
	}
	return "", fmt.Errorf("%s does not exist on the VPS", remotePath)
}

// splitRemote splits a remote POSIX path into its parent and last element.
func splitRemote(p string) (parent, base string, err error) {
	p = strings.TrimRight(strings.TrimSpace(p), "/")
	if p == "" || p == "~" {
		return "", "", errors.New("choose a folder inside the home directory, not the directory itself")
	}
	parent, base = path.Dir(p), path.Base(p)
	if base == "." || base == ".." || base == "~" {
		return "", "", errors.New("invalid remote folder")
	}
	return parent, base, nil
}

// uniqueTarget returns a path in dir for name that does not exist yet.
func uniqueTarget(dir, name string) string {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	if ext == name { // dotfile or folder named like ".x"
		stem, ext = name, ""
	}
	for n := 0; ; n++ {
		cand := name
		if n > 0 {
			cand = fmt.Sprintf("%s (%d)%s", stem, n, ext)
		}
		target := filepath.Join(dir, cand)
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			return target
		}
	}
}

// downloadDir streams "tar -c" of the remote folder into a scratch folder,
// then moves the result into localDir under a name that is not taken. The
// local tar refuses absolute paths and ".." entries by default.
func (c Client) downloadDir(ctx context.Context, remotePath, localDir string) (string, error) {
	parent, base, err := splitRemote(remotePath)
	if err != nil {
		return "", err
	}
	tarPath, err := localTar()
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(localDir, 0o755); err != nil {
		return "", err
	}
	scratch, err := os.MkdirTemp(localDir, ".instabox-download-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratch)
	ssh, err := c.command(ctx, "tar -cf - -C "+Quote(parent)+" -- "+single(base))
	if err != nil {
		return "", err
	}
	unpack := exec.CommandContext(ctx, tarPath, "-xf", "-")
	unpack.Dir = scratch
	var sshErr, unpackErr bytes.Buffer
	ssh.Stderr, unpack.Stderr = &sshErr, &unpackErr
	out, err := ssh.StdoutPipe()
	if err != nil {
		return "", err
	}
	unpack.Stdin = out
	if err = ssh.Start(); err != nil {
		return "", err
	}
	unpackRun := unpack.Run()
	sshWait := ssh.Wait()
	if sshWait != nil {
		return "", friendly(sshWait, sshErr.String())
	}
	if unpackRun != nil {
		return "", friendly(unpackRun, unpackErr.String())
	}
	if _, err = os.Stat(filepath.Join(scratch, base)); err != nil {
		return "", fmt.Errorf("the VPS folder %s was empty or could not be read", remotePath)
	}
	target := uniqueTarget(localDir, base)
	if err = os.Rename(filepath.Join(scratch, base), target); err != nil {
		return "", err
	}
	return target, nil
}

// DownloadToDir saves a remote file or folder into localDir without
// overwriting anything (a numeric suffix is added) and returns the saved path.
func (c Client) DownloadToDir(ctx context.Context, remotePath, localDir string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	kind, err := c.Kind(ctx, remotePath)
	if err != nil {
		return "", err
	}
	if kind == "dir" {
		return c.downloadDir(ctx, remotePath, localDir)
	}
	name := path.Base(strings.ReplaceAll(strings.TrimRight(remotePath, "/"), `\`, "/"))
	if ValidName(name) != nil {
		name = "download"
	}
	if err = os.MkdirAll(localDir, 0o755); err != nil {
		return "", err
	}
	var f *os.File
	var target string
	for n := 0; n < 1000; n++ {
		target = uniqueTarget(localDir, name)
		f, err = os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return "", err
		}
		f = nil
	}
	if f == nil {
		return "", errors.New("could not choose a free file name")
	}
	err = c.Download(ctx, remotePath, f)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(target)
		return "", err
	}
	return target, nil
}
