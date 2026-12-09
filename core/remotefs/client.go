package remotefs

import (
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hasdev/forge-ade/core/explorer"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// Client wraps an SSH and SFTP connection to a remote machine.
type Client struct {
	config     SSHConfig
	sshClient  *ssh.Client
	sftpClient *sftp.Client
	mu         sync.RWMutex
	createdAt  time.Time
	closed     bool

	stopWatcher chan struct{}

	askpassMu   sync.Mutex
	askpassPath string
}

// ProgressFunc reports connection handshake progression.
type ProgressFunc func(phase string, detail string)

// Dial creates a new SSH and SFTP client from the provided configuration.
// hostKeyDir is the trust-on-first-use host key store; passing an empty dir
// is an error — there is deliberately no way to skip host key verification.
func Dial(cfg SSHConfig, hostKeyDir string) (*Client, error) {
	return DialWithProgress(cfg, hostKeyDir, nil)
}

// hostKeyPath returns the file pinning the host key for host:port. The host
// part is sanitized to a safe filename.
func hostKeyPath(keysDir, host string, port int) string {
	safe := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, strings.ToLower(host))
	return filepath.Join(keysDir, fmt.Sprintf("%s_%d.key", safe, port))
}

// formatHostKey renders a public key as "keytype base64key" — the same shape
// stored in the key files.
func formatHostKey(key ssh.PublicKey) string {
	return key.Type() + " " + base64.StdEncoding.EncodeToString(key.Marshal())
}

// tofuHostKeyCallback implements trust-on-first-use: the first connection to
// a host:port pins its key in <keysDir>/<host>_<port>.key (0600, content
// "keytype base64key"); later connections must present the exact same key.
// On mismatch the error names the file to delete in order to re-trust.
func tofuHostKeyCallback(keysDir, host string, port int) ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if key == nil {
			return fmt.Errorf("ssh server %s:%d presented no host key", host, port)
		}
		if err := os.MkdirAll(keysDir, 0o700); err != nil {
			return fmt.Errorf("ssh host key store %s: %w", keysDir, err)
		}
		keyPath := hostKeyPath(keysDir, host, port)
		presented := formatHostKey(key)

		if data, err := os.ReadFile(keyPath); err == nil {
			if strings.TrimSpace(string(data)) == presented {
				return nil
			}
			return fmt.Errorf(
				"ssh host key mismatch for %s:%d: the server now presents %q but %q is pinned in %s. If you are sure the server legitimately changed its key, delete that file and reconnect",
				host, port, presented, strings.TrimSpace(string(data)), keyPath)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("read pinned ssh host key for %s:%d: %w", host, port, err)
		}

		// First contact with this host:port — pin the key for future connects.
		if err := os.WriteFile(keyPath, []byte(presented+"\n"), 0o600); err != nil {
			return fmt.Errorf("pin ssh host key for %s:%d: %w", host, port, err)
		}
		return nil
	}
}

// DialWithProgress creates an SSH and SFTP client while emitting handshake progress phases.
func DialWithProgress(cfg SSHConfig, hostKeyDir string, onProgress ProgressFunc) (*Client, error) {
	if cfg.Port <= 0 {
		cfg.Port = 22
	}
	if cfg.User == "" {
		return nil, fmt.Errorf("ssh username is required")
	}
	if cfg.Host == "" {
		return nil, fmt.Errorf("ssh host is required")
	}
	if strings.TrimSpace(hostKeyDir) == "" {
		return nil, fmt.Errorf("ssh host key store directory is not configured; refusing to connect without host key verification")
	}

	authMethods := []ssh.AuthMethod{}

	switch cfg.AuthType {
	case "password":
		if cfg.Password == "" {
			return nil, fmt.Errorf("password is required for password authentication")
		}
		authMethods = append(authMethods, ssh.Password(cfg.Password))

	case "key_file", "key":
		keyPath := cfg.KeyPath
		if keyPath == "" {
			// Try default keys if not specified
			home, _ := os.UserHomeDir()
			for _, defKey := range []string{"id_ed25519", "id_rsa"} {
				candidate := filepath.Join(home, ".ssh", defKey)
				if _, err := os.Stat(candidate); err == nil {
					keyPath = candidate
					break
				}
			}
		} else {
			keyPath = expandHomeDir(keyPath)
		}

		if keyPath == "" {
			return nil, fmt.Errorf("no ssh private key found")
		}

		keyBytes, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, fmt.Errorf("read private key %s: %w", keyPath, err)
		}

		var signer ssh.Signer
		if cfg.KeyPassphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(cfg.KeyPassphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(keyBytes)
		}
		if err != nil {
			return nil, fmt.Errorf("parse private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))

	case "agent":
		if sock := os.Getenv("SSH_AUTH_SOCK"); sock != "" {
			conn, err := net.Dial("unix", sock)
			if err == nil {
				ag := agent.NewClient(conn)
				authMethods = append(authMethods, ssh.PublicKeysCallback(ag.Signers))
			}
		}
		if len(authMethods) == 0 {
			return nil, fmt.Errorf("ssh-agent not available or no keys found")
		}

	default:
		// Try key auth first, then password if provided
		if cfg.KeyPath != "" {
			keyPath := expandHomeDir(cfg.KeyPath)
			if keyBytes, err := os.ReadFile(keyPath); err == nil {
				var signer ssh.Signer
				if cfg.KeyPassphrase != "" {
					signer, _ = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(cfg.KeyPassphrase))
				} else {
					signer, _ = ssh.ParsePrivateKey(keyBytes)
				}
				if signer != nil {
					authMethods = append(authMethods, ssh.PublicKeys(signer))
				}
			}
		}
		if cfg.Password != "" {
			authMethods = append(authMethods, ssh.Password(cfg.Password))
		}
	}

	if len(authMethods) == 0 {
		return nil, fmt.Errorf("no valid authentication method configured")
	}

	sshConfig := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            authMethods,
		HostKeyCallback: tofuHostKeyCallback(hostKeyDir, cfg.Host, cfg.Port),
		Timeout:         12 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	if onProgress != nil {
		onProgress("handshake", fmt.Sprintf("establishing tcp connection and performing ssh handshake with %s", addr))
	}
	sshConn, err := ssh.Dial("tcp", addr, sshConfig)
	if err != nil {
		return nil, fmt.Errorf("ssh dial %s: %w", addr, err)
	}

	if onProgress != nil {
		onProgress("sftp_init", fmt.Sprintf("initializing sftp subsystem on %s", addr))
	}
	sftpClient, err := sftp.NewClient(sshConn)
	if err != nil {
		sshConn.Close()
		return nil, fmt.Errorf("sftp init on %s: %w", addr, err)
	}

	// Verify remote path or resolve default
	remotePath := cfg.RemotePath
	if remotePath == "" || remotePath == "~" {
		wd, err := sftpClient.Getwd()
		if err == nil && wd != "" {
			remotePath = wd
		} else {
			remotePath = "/"
		}
	}
	cfg.RemotePath = path.Clean(remotePath)

	if onProgress != nil {
		onProgress("ready", fmt.Sprintf("handshake succeeded, connected to %s", addr))
	}

	return &Client{
		config:     cfg,
		sshClient:  sshConn,
		sftpClient: sftpClient,
		createdAt:  time.Now(),
	}, nil
}

// Config returns the SSH configuration for this client.
func (c *Client) Config() SSHConfig {
	return c.config
}

// IsClosed reports whether this client's SSH/SFTP connection has closed or dropped.
func (c *Client) IsClosed() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.closed
}

// StartWatcher begins watching the SSH connection for drops or unexpected disconnects.
// When disconnected, onDisconnect is called once with the triggering error.
func (c *Client) StartWatcher(onDisconnect func(err error)) {
	c.mu.Lock()
	if c.closed || c.stopWatcher != nil {
		c.mu.Unlock()
		return
	}
	c.stopWatcher = make(chan struct{})
	stopCh := c.stopWatcher
	c.mu.Unlock()

	go func() {
		waitDone := make(chan error, 1)
		go func() {
			c.mu.RLock()
			client := c.sshClient
			c.mu.RUnlock()

			if client != nil {
				waitDone <- client.Wait()
			} else {
				waitDone <- io.EOF
			}
		}()

		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()

		var disconnectErr error

		for {
			select {
			case <-stopCh:
				return

			case err := <-waitDone:
				disconnectErr = err
				goto handleDisconnect

			case <-ticker.C:
				c.mu.RLock()
				isClosed := c.closed
				client := c.sshClient
				c.mu.RUnlock()

				if isClosed || client == nil {
					return
				}

				// Periodic keepalive ping with an 8s timeout to detect silent half-open socket drops
				pingErrCh := make(chan error, 1)
				go func(cl *ssh.Client) {
					_, _, err := cl.SendRequest("keepalive@openssh.com", true, nil)
					pingErrCh <- err
				}(client)
				select {
				case <-stopCh:
					return
				case err := <-pingErrCh:
					if err != nil {
						disconnectErr = err
						goto handleDisconnect
					}
				case <-time.After(8 * time.Second):
					disconnectErr = fmt.Errorf("ssh keepalive timed out after 8s")
					_ = client.Close()
					goto handleDisconnect
				}
			}
		}

	handleDisconnect:
		c.mu.Lock()
		alreadyClosed := c.closed
		c.closed = true
		c.mu.Unlock()

		if !alreadyClosed && onDisconnect != nil {
			if disconnectErr == nil {
				disconnectErr = fmt.Errorf("remote server closed connection")
			}
			onDisconnect(disconnectErr)
		}
	}()
}

// Close closes both SFTP and SSH connections.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	if c.stopWatcher != nil {
		close(c.stopWatcher)
		c.stopWatcher = nil
	}
	if c.askpassPath != "" {
		dir := filepath.Dir(c.askpassPath)
		if strings.HasPrefix(filepath.Base(dir), "forge-ssh-askpass-") {
			_ = os.RemoveAll(dir)
		} else {
			_ = os.Remove(c.askpassPath)
		}
		c.askpassPath = ""
	}
	var errs []string
	if c.sftpClient != nil {
		if err := c.sftpClient.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if c.sshClient != nil {
		if err := c.sshClient.Close(); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("error closing client: %s", strings.Join(errs, "; "))
	}
	return nil
}

// shellQuote single-quotes a path for safe use inside a remote shell command.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// remoteTmuxSessionName builds a deterministic, tmux-safe session name for a
// (connection, remotePath) pair so reconnecting re-attaches to the exact latest
// shell session for that workspace.
func remoteTmuxSessionName(connID, remotePath string) string {
	cleanID := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, strings.TrimSpace(connID))
	if cleanID == "" {
		cleanID = "ssh"
	}
	if len(cleanID) > 20 {
		cleanID = cleanID[:20]
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(path.Clean(remotePath)))
	return fmt.Sprintf("forge-%s-%08x", cleanID, h.Sum32())
}

// SSHCommand builds the argv of a LOCAL ssh process that, when run under a
// PTY, drops the user into an interactive login shell on the remote host at
// remotePath. When tmux is installed on the remote host it auto-attaches to a
// persistent per-workspace session ("tmux new-session -A -s ...") so processes
// survive disconnects and reconnects resume the latest session; otherwise it
// falls back cleanly to "exec $SHELL -l".
// For password (or passphrase-protected key) connections it also returns
// SSH_ASKPASS env vars wired to a per-connection helper script.
func (c *Client) SSHCommand(remotePath string) (string, []string, []string) {
	return c.SSHCommandForSession(remotePath, "")
}

// SSHCommandForSession builds the SSH command like SSHCommand, optionally
// appending sessionSuffix to the tmux session name so opening a new terminal
// tab starts an independent tmux session instead of attaching to the same one.
func (c *Client) SSHCommandForSession(remotePath, sessionSuffix string) (string, []string, []string) {
	cfg := c.Config()
	args := []string{
		"-p", strconv.Itoa(cfg.Port),
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=2",
	}
	if cfg.AuthType == "key_file" && cfg.KeyPath != "" {
		args = append(args, "-i", cfg.KeyPath)
	}
	sessName := remoteTmuxSessionName(cfg.ID, remotePath)
	if cleanSuffix := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, strings.TrimSpace(sessionSuffix)); cleanSuffix != "" {
		sessName += "-" + cleanSuffix
	}
	qPath := shellQuote(remotePath)
	qSess := shellQuote(sessName)
	remoteCmd := fmt.Sprintf(
		"cd %s && if command -v tmux >/dev/null 2>&1; then tmux has-session -t %s 2>/dev/null || tmux new-session -d -s %s -c %s; tmux set-option -t %s mouse on >/dev/null 2>&1; tmux set-option -t %s history-limit 50000 >/dev/null 2>&1; exec tmux attach-session -t %s; else exec $SHELL -l; fi",
		qPath, qSess, qSess, qPath, qSess, qSess, qSess,
	)
	args = append(args, cfg.User+"@"+cfg.Host, "-t", remoteCmd)

	var env []string
	if secret := c.promptSecret(); secret != "" {
		if script, err := c.ensureAskpass(secret); err == nil {
			env = append(env,
				"SSH_ASKPASS="+script,
				"SSH_ASKPASS_REQUIRE=force",
				"DISPLAY=forge-ade-askpass",
			)
		}
	}
	return "ssh", args, env
}

// promptSecret returns the credential a spawned ssh process would interactively
// prompt for: the login password for password auth, or the key passphrase for
// passphrase-protected keys. Empty for key/agent auth (no prompt expected).
func (c *Client) promptSecret() string {
	cfg := c.Config()
	switch cfg.AuthType {
	case "password":
		return cfg.Password
	case "key_file", "key":
		return cfg.KeyPassphrase
	default:
		if cfg.Password != "" {
			return cfg.Password
		}
		return ""
	}
}

// ensureAskpass writes a tiny helper script that prints secret, so ssh's
// SSH_ASKPASS machinery can answer its own password prompt non-interactively.
// The file lives in a user-only temp dir with 0600 permissions and is deleted
// when the connection closes.
func (c *Client) ensureAskpass(secret string) (string, error) {
	c.askpassMu.Lock()
	defer c.askpassMu.Unlock()
	if c.askpassPath != "" {
		return c.askpassPath, nil
	}
	dir, err := os.MkdirTemp("", "forge-ssh-askpass-")
	if err != nil {
		return "", err
	}
	_ = os.Chmod(dir, 0o700)
	script := filepath.Join(dir, "askpass.sh")
	body := "#!/bin/sh\necho '" + strings.ReplaceAll(secret, "'", `'\''`) + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	if err := os.Chmod(script, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	c.askpassPath = script
	return script, nil
}

// ListDirectory lists entries in a remote directory at depth 1.
func (c *Client) ListDirectory(dirPath string) ([]*explorer.FileInfo, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.sftpClient == nil {
		return nil, fmt.Errorf("sftp client is closed")
	}

	cleanDir := path.Clean(dirPath)
	entries, err := c.sftpClient.ReadDir(cleanDir)
	if err != nil {
		return nil, fmt.Errorf("sftp readdir %s: %w", cleanDir, err)
	}

	var items []*explorer.FileInfo
	for _, entry := range entries {
		name := entry.Name()
		fullPath := path.Join(cleanDir, name)
		isDir := entry.IsDir()

		items = append(items, &explorer.FileInfo{
			Name:       name,
			Path:       fullPath,
			IsDir:      isDir,
			Size:       entry.Size(),
			Mode:       entry.Mode().String(),
			ModTime:    entry.ModTime().Format("2006-01-02 15:04:05"),
			Hidden:     strings.HasPrefix(name, "."),
			GitIgnored: false,
		})
	}

	// Directories first, then alphabetical
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return items[i].Name < items[j].Name
	})

	return items, nil
}

const maxRemoteReadBytes = 20 << 20 // 20 MiB guard against OOM on giant remote logs/dumps

// ReadFile reads the full contents of a remote file (up to 20 MiB).
func (c *Client) ReadFile(filePath string) ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.sftpClient == nil {
		return nil, fmt.Errorf("sftp client is closed")
	}

	cleanPath := path.Clean(filePath)
	f, err := c.sftpClient.Open(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("sftp open %s: %w", cleanPath, err)
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxRemoteReadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("sftp read %s: %w", cleanPath, err)
	}
	if int64(len(data)) > maxRemoteReadBytes {
		return nil, fmt.Errorf("remote file %s exceeds 20 MB editor limit", cleanPath)
	}
	return data, nil
}

// StatSize returns the size in bytes of a remote file (SFTP stat).
func (c *Client) StatSize(filePath string) (int64, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.sftpClient == nil {
		return -1, fmt.Errorf("sftp client is closed")
	}
	info, err := c.sftpClient.Stat(path.Clean(filePath))
	if err != nil {
		return -1, fmt.Errorf("sftp stat %s: %w", path.Clean(filePath), err)
	}
	if info.IsDir() {
		return -1, fmt.Errorf("sftp stat %s: is a directory", path.Clean(filePath))
	}
	return info.Size(), nil
}

// WriteFile writes data to a remote file atomically when possible (temp file +
// PosixRename), avoiding unnecessary MkdirAll round-trips on existing parent dirs.
func (c *Client) WriteFile(filePath string, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanPath := path.Clean(filePath)
	parent := path.Dir(cleanPath)
	tmpPath := path.Join(parent, fmt.Sprintf(".forge-tmp-%d-%s", time.Now().UnixNano(), path.Base(cleanPath)))

	f, err := c.sftpClient.Create(tmpPath)
	if err != nil {
		// Parent directory may not exist yet: create it once and retry.
		if mkErr := c.sftpClient.MkdirAll(parent); mkErr != nil {
			return fmt.Errorf("sftp mkdirall %s: %w", parent, mkErr)
		}
		f, err = c.sftpClient.Create(tmpPath)
		if err != nil {
			return fmt.Errorf("sftp create %s: %w", cleanPath, err)
		}
	}

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = c.sftpClient.Remove(tmpPath)
		return fmt.Errorf("sftp write %s: %w", cleanPath, err)
	}
	if err := f.Close(); err != nil {
		_ = c.sftpClient.Remove(tmpPath)
		return fmt.Errorf("sftp close %s: %w", cleanPath, err)
	}

	if err := c.sftpClient.PosixRename(tmpPath, cleanPath); err != nil {
		// Fallback for SFTP servers without posix-rename@openssh.com extension.
		_ = c.sftpClient.Remove(tmpPath)
		direct, derr := c.sftpClient.Create(cleanPath)
		if derr != nil {
			return fmt.Errorf("sftp create %s: %w", cleanPath, derr)
		}
		if _, werr := direct.Write(data); werr != nil {
			_ = direct.Close()
			return fmt.Errorf("sftp write %s: %w", cleanPath, werr)
		}
		if cerr := direct.Close(); cerr != nil {
			return fmt.Errorf("sftp close %s: %w", cleanPath, cerr)
		}
	}
	return nil
}

// CreateFile creates an empty remote file.
func (c *Client) CreateFile(filePath string) error {
	return c.WriteFile(filePath, []byte{})
}

// CreateFolder creates a remote directory and any missing parents.
func (c *Client) CreateFolder(folderPath string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanPath := path.Clean(folderPath)
	if err := c.sftpClient.MkdirAll(cleanPath); err != nil {
		return fmt.Errorf("sftp mkdirall %s: %w", cleanPath, err)
	}
	return nil
}

// DeleteFile removes a remote file or recursively deletes a directory.
func (c *Client) DeleteFile(targetPath string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanPath := path.Clean(targetPath)
	stat, err := c.sftpClient.Stat(cleanPath)
	if err != nil {
		return fmt.Errorf("sftp stat %s: %w", cleanPath, err)
	}

	if stat.IsDir() {
		return c.removeDirRecursive(cleanPath)
	}
	return c.sftpClient.Remove(cleanPath)
}

func (c *Client) removeDirRecursive(dirPath string) error {
	entries, err := c.sftpClient.ReadDir(dirPath)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		sub := path.Join(dirPath, entry.Name())
		if entry.IsDir() {
			if err := c.removeDirRecursive(sub); err != nil {
				return err
			}
		} else {
			if err := c.sftpClient.Remove(sub); err != nil {
				return err
			}
		}
	}
	return c.sftpClient.RemoveDirectory(dirPath)
}

// RenameFile renames or moves a remote file or folder.
func (c *Client) RenameFile(oldPath, newPath string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanOld := path.Clean(oldPath)
	cleanNew := path.Clean(newPath)
	parent := path.Dir(cleanNew)
	_ = c.sftpClient.MkdirAll(parent)

	if err := c.sftpClient.Rename(cleanOld, cleanNew); err != nil {
		return fmt.Errorf("sftp rename %s -> %s: %w", cleanOld, cleanNew, err)
	}
	return nil
}

// CopyPath copies a file or folder recursively on the remote system.
func (c *Client) CopyPath(src, dst string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanSrc := path.Clean(src)
	cleanDst := path.Clean(dst)

	stat, err := c.sftpClient.Stat(cleanSrc)
	if err != nil {
		return fmt.Errorf("sftp stat src %s: %w", cleanSrc, err)
	}

	if stat.IsDir() {
		return c.copyDirRecursive(cleanSrc, cleanDst)
	}
	return c.copyFileSingle(cleanSrc, cleanDst)
}

func (c *Client) copyFileSingle(src, dst string) error {
	_ = c.sftpClient.MkdirAll(path.Dir(dst))

	srcFile, err := c.sftpClient.Open(src)
	if err != nil {
		return err
	}
	defer srcFile.Close()

	dstFile, err := c.sftpClient.Create(dst)
	if err != nil {
		return err
	}
	defer dstFile.Close()

	_, err = io.Copy(dstFile, srcFile)
	return err
}

func (c *Client) copyDirRecursive(srcDir, dstDir string) error {
	if err := c.sftpClient.MkdirAll(dstDir); err != nil {
		return err
	}
	entries, err := c.sftpClient.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		subSrc := path.Join(srcDir, entry.Name())
		subDst := path.Join(dstDir, entry.Name())
		if entry.IsDir() {
			if err := c.copyDirRecursive(subSrc, subDst); err != nil {
				return err
			}
		} else {
			if err := c.copyFileSingle(subSrc, subDst); err != nil {
				return err
			}
		}
	}
	return nil
}

// UploadFile streams a local file to a remote file path over SFTP.
func (c *Client) UploadFile(localPath, remotePath string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanRemote := path.Clean(remotePath)
	parent := path.Dir(cleanRemote)
	if err := c.sftpClient.MkdirAll(parent); err != nil {
		return fmt.Errorf("sftp mkdirall %s: %w", parent, err)
	}

	srcFile, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("open local file %s: %w", localPath, err)
	}
	defer srcFile.Close()

	dstFile, err := c.sftpClient.Create(cleanRemote)
	if err != nil {
		return fmt.Errorf("sftp create %s: %w", cleanRemote, err)
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return fmt.Errorf("sftp upload %s -> %s: %w", localPath, cleanRemote, err)
	}
	return nil
}

// UploadDir recursively uploads a local directory to a remote directory over SFTP.
func (c *Client) UploadDir(localDir, remoteDir string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanRemote := path.Clean(remoteDir)
	return c.uploadDirInternal(localDir, cleanRemote)
}

func (c *Client) uploadDirInternal(localDir, remoteDir string) error {
	if err := c.sftpClient.MkdirAll(remoteDir); err != nil {
		return fmt.Errorf("sftp mkdirall %s: %w", remoteDir, err)
	}

	entries, err := os.ReadDir(localDir)
	if err != nil {
		return fmt.Errorf("read local dir %s: %w", localDir, err)
	}

	for _, entry := range entries {
		subLocal := filepath.Join(localDir, entry.Name())
		subRemote := path.Join(remoteDir, entry.Name())
		if entry.IsDir() {
			if err := c.uploadDirInternal(subLocal, subRemote); err != nil {
				return err
			}
		} else {
			srcFile, err := os.Open(subLocal)
			if err != nil {
				return fmt.Errorf("open local file %s: %w", subLocal, err)
			}
			dstFile, err := c.sftpClient.Create(subRemote)
			if err != nil {
				srcFile.Close()
				return fmt.Errorf("sftp create %s: %w", subRemote, err)
			}
			_, cpErr := io.Copy(dstFile, srcFile)
			srcFile.Close()
			dstFile.Close()
			if cpErr != nil {
				return fmt.Errorf("sftp copy %s -> %s: %w", subLocal, subRemote, cpErr)
			}
		}
	}
	return nil
}

// DownloadFile streams a remote file to a local destination file path.
func (c *Client) DownloadFile(remotePath, localPath string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed || c.sftpClient == nil {
		return fmt.Errorf("sftp client is closed")
	}

	cleanRemote := path.Clean(remotePath)
	if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
		return fmt.Errorf("mkdir local dir %s: %w", filepath.Dir(localPath), err)
	}

	srcFile, err := c.sftpClient.Open(cleanRemote)
	if err != nil {
		return fmt.Errorf("sftp open %s: %w", cleanRemote, err)
	}
	defer srcFile.Close()

	dstFile, err := os.Create(localPath)
	if err != nil {
		return fmt.Errorf("create local file %s: %w", localPath, err)
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		return fmt.Errorf("download copy %s -> %s: %w", cleanRemote, localPath, err)
	}
	return nil
}

func expandHomeDir(p string) string {
	if strings.HasPrefix(p, "~/") || p == "~" {
		home, err := os.UserHomeDir()
		if err == nil {
			if p == "~" {
				return home
			}
			return filepath.Join(home, p[2:])
		}
	}
	return p
}
