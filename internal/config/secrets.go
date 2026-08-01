package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zalando/go-keyring"
)

// Secrets are stored via go-keyring, a cross-platform abstraction over the OS
// credential store (macOS Keychain, Windows Credential Manager, libsecret on
// Linux). Items are keyed by a fixed service name and a per-server account.
// Two kinds of secrets are stored:
//   - the account password, account = "pw:<host>"
//   - the cached session (sid + synotoken), account = "session:<host>"
//
// Headless Linux boxes (a Raspberry Pi over SSH, a container, a systemd unit)
// usually have no Secret Service provider on the session bus, so the keyring
// calls fail with "org.freedesktop.secrets was not provided by any .service
// files". There we fall back to a 0600 file next to the config. Set
// SYPHOCLI_SECRET_STORE to "keyring" or "file" to pin the choice.
const keyringService = "syphocli"

// ErrNotFound is returned when no matching secret exists.
var ErrNotFound = errors.New("secret not found")

type backend int

const (
	backendKeyring backend = iota
	backendFile
)

var (
	backendOnce sync.Once
	backendKind backend
	fileMu      sync.Mutex
)

// resolveBackend picks the secret store once per process: the env override if
// set, otherwise the OS keyring when it actually answers, otherwise the file.
func resolveBackend() backend {
	backendOnce.Do(func() {
		switch strings.ToLower(strings.TrimSpace(os.Getenv("SYPHOCLI_SECRET_STORE"))) {
		case "file":
			backendKind = backendFile
			return
		case "keyring", "os":
			backendKind = backendKeyring
			return
		}
		if keyringAvailable() {
			backendKind = backendKeyring
			return
		}
		backendKind = backendFile
	})
	return backendKind
}

// keyringAvailable probes the OS keyring with a harmless read. A "not found"
// answer means the backend is alive; anything else (no D-Bus session, no
// libsecret provider, unsupported platform) means it is not usable.
func keyringAvailable() bool {
	_, err := keyring.Get(keyringService, "__syphocli_probe__")
	return err == nil || errors.Is(err, keyring.ErrNotFound)
}

// UsingFileStore reports whether secrets live in a plain file rather than the
// OS keyring, so commands can warn about it.
func UsingFileStore() bool { return resolveBackend() == backendFile }

// StoreDescription describes where secrets are kept, for user-facing messages.
func StoreDescription() string {
	if resolveBackend() == backendKeyring {
		return fmt.Sprintf("OS keyring (service %q)", keyringService)
	}
	p, err := SecretsPath()
	if err != nil {
		return "local credentials file"
	}
	return p
}

// SecretsPath returns the fallback credentials file location
// (alongside config.yaml).
func SecretsPath() (string, error) {
	p, err := Path()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(p), "credentials.json"), nil
}

func setSecret(account, secret string) error {
	if resolveBackend() == backendKeyring {
		return keyring.Set(keyringService, account, secret)
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	m, err := fileLoad()
	if err != nil {
		return err
	}
	m[account] = secret
	return fileSave(m)
}

func getSecret(account string) (string, error) {
	if resolveBackend() == backendKeyring {
		v, err := keyring.Get(keyringService, account)
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		return v, nil
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	m, err := fileLoad()
	if err != nil {
		return "", err
	}
	v, ok := m[account]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func deleteSecret(account string) error {
	if resolveBackend() == backendKeyring {
		err := keyring.Delete(keyringService, account)
		if errors.Is(err, keyring.ErrNotFound) {
			return nil // ignore "not found"
		}
		return err
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	m, err := fileLoad()
	if err != nil {
		return err
	}
	if _, ok := m[account]; !ok {
		return nil
	}
	delete(m, account)
	return fileSave(m)
}

// fileLoad reads the credentials file, returning an empty map when absent.
func fileLoad() (map[string]string, error) {
	p, err := SecretsPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	m := map[string]string{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("reading %s: %w", p, err)
	}
	return m, nil
}

// fileSave writes the credentials file 0600, replacing it atomically so a
// crash mid-write cannot leave a truncated store behind.
func fileSave(m map[string]string) error {
	p, err := SecretsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".credentials-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), p)
}

// SetPassword stores the account password for a server host.
func SetPassword(host, password string) error { return setSecret("pw:"+host, password) }

// GetPassword retrieves the stored password for a server host.
func GetPassword(host string) (string, error) { return getSecret("pw:" + host) }

// Session is a cached login session for silent re-auth avoidance.
type Session struct {
	SID       string
	SynoToken string
}

// SetSession caches the session (sid + token) for a host.
func SetSession(host string, s Session) error {
	return setSecret("session:"+host, s.SID+"\n"+s.SynoToken)
}

// GetSession retrieves the cached session for a host.
func GetSession(host string) (Session, error) {
	v, err := getSecret("session:" + host)
	if err != nil {
		return Session{}, err
	}
	parts := strings.SplitN(v, "\n", 2)
	s := Session{SID: parts[0]}
	if len(parts) > 1 {
		s.SynoToken = parts[1]
	}
	return s, nil
}

// Clear removes both the password and cached session for a host.
func Clear(host string) {
	_ = deleteSecret("pw:" + host)
	_ = deleteSecret("session:" + host)
}
