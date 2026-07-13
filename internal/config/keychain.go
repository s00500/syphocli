package config

import (
	"errors"
	"os/exec"
	"strings"
)

// Keychain stores secrets in the macOS login keychain via the `security` CLI, keyed by
// a fixed service name and per-server account. Two kinds of secrets are stored:
//   - the account password, account = "pw:<host>"
//   - the cached session (sid + synotoken), account = "session:<host>"
const keychainService = "syphocli"

// ErrNotFound is returned when no matching keychain item exists.
var ErrNotFound = errors.New("keychain item not found")

func setSecret(account, secret string) error {
	// -U updates in place if the item already exists.
	cmd := exec.Command("security", "add-generic-password",
		"-s", keychainService, "-a", account, "-w", secret, "-U")
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return nil
}

func getSecret(account string) (string, error) {
	cmd := exec.Command("security", "find-generic-password",
		"-s", keychainService, "-a", account, "-w")
	out, err := cmd.Output()
	if err != nil {
		return "", ErrNotFound
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func deleteSecret(account string) error {
	cmd := exec.Command("security", "delete-generic-password",
		"-s", keychainService, "-a", account)
	_ = cmd.Run() // ignore "not found"
	return nil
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
	deleteSecret("pw:" + host)
	deleteSecret("session:" + host)
}
