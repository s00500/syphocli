package config

import (
	"errors"
	"strings"

	"github.com/zalando/go-keyring"
)

// Secrets are stored via go-keyring, a cross-platform abstraction over the OS
// credential store (macOS Keychain, Windows Credential Manager, libsecret on
// Linux). Items are keyed by a fixed service name and a per-server account.
// Two kinds of secrets are stored:
//   - the account password, account = "pw:<host>"
//   - the cached session (sid + synotoken), account = "session:<host>"
const keyringService = "syphocli"

// ErrNotFound is returned when no matching secret exists.
var ErrNotFound = errors.New("secret not found")

func setSecret(account, secret string) error {
	return keyring.Set(keyringService, account, secret)
}

func getSecret(account string) (string, error) {
	v, err := keyring.Get(keyringService, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	return v, nil
}

func deleteSecret(account string) error {
	err := keyring.Delete(keyringService, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil // ignore "not found"
	}
	return err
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
