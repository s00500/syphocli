// Package cli wires the cobra command tree onto the api client.
package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/s00500/syphocli/internal/api"
	"github.com/s00500/syphocli/internal/config"
	"github.com/spf13/cobra"
)

// global flags shared across commands.
var (
	flagServer string
	flagSpace  string
	flagOTP    string
	flagJSON   bool
)

// NewRootCmd builds the top-level command tree.
func NewRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "syphocli",
		Short:         "Command-line client for Synology Photos",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&flagServer, "server", "", "Synology Photos base URL (overrides config)")
	root.PersistentFlags().StringVar(&flagSpace, "space", "", "photo space: personal|shared (overrides config default)")
	root.PersistentFlags().StringVar(&flagOTP, "otp", "", "2FA one-time code (only if 2FA is enabled)")
	root.PersistentFlags().BoolVar(&flagJSON, "json", false, "output JSON instead of tables")

	root.AddCommand(
		newLoginCmd(),
		newLogoutCmd(),
		newWhoamiCmd(),
		newUploadCmd(),
		newAlbumCmd(),
		newShareCmd(),
		newCheckCmd(),
		newItemCmd(),
	)
	return root
}

// resolveServer returns the server URL from flag or config, erroring if unset.
func resolveServer(cfg config.Config) (string, error) {
	if flagServer != "" {
		return flagServer, nil
	}
	if cfg.Server != "" {
		return cfg.Server, nil
	}
	return "", fmt.Errorf("no server configured; run `syphocli login --server <url>` or pass --server")
}

// resolveSpace returns the chosen space, defaulting to config then personal.
func resolveSpace(cfg config.Config) api.Space {
	s := flagSpace
	if s == "" {
		s = cfg.DefaultSpace
	}
	if strings.EqualFold(s, "shared") || strings.EqualFold(s, "team") {
		return api.Shared
	}
	return api.Personal
}

// hostOf extracts the host used as the keyring account key.
func hostOf(server string) string {
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		return u.Host
	}
	return server
}

// newAuthedClient builds a client, restores the cached session, and wires silent
// re-login from the stored password so expired sessions recover transparently.
func newAuthedClient() (*api.Client, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	server, err := resolveServer(cfg)
	if err != nil {
		return nil, err
	}
	client, err := api.NewClient(server, resolveSpace(cfg))
	if err != nil {
		return nil, err
	}
	if cfg.WebAPIRoot != "" {
		client.WebAPIRoot = cfg.WebAPIRoot
	}
	host := hostOf(server)

	if sess, err := config.GetSession(host); err == nil {
		client.SetSession(sess.SID, sess.SynoToken)
	}

	account := cfg.User
	client.ReLogin = func() error {
		pw, err := config.GetPassword(host)
		if err != nil {
			return fmt.Errorf("no stored password; run `syphocli login`")
		}
		if err := client.Login(api.Credentials{Account: account, Passwd: pw, OTPCode: flagOTP}); err != nil {
			return err
		}
		sid, tok := client.Session()
		_ = config.SetSession(host, config.Session{SID: sid, SynoToken: tok})
		return nil
	}
	return client, nil
}

// newAlbumClient returns an authed client pinned to the personal space, since albums
// and album share links are a personal-space-only concept in Synology Photos (the
// shared/team space is folder-organized and exposes no album API).
func newAlbumClient() (*api.Client, error) {
	client, err := newAuthedClient()
	if err != nil {
		return nil, err
	}
	if client.Space != api.Personal {
		fmt.Fprintln(os.Stderr, "note: albums live in the personal space; ignoring --space shared")
		client.Space = api.Personal
	}
	return client, nil
}

// printJSON writes v as indented JSON to stdout.
func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
