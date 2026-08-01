package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"syscall"

	"github.com/s00500/syphocli/internal/api"
	"github.com/s00500/syphocli/internal/config"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

func newLoginCmd() *cobra.Command {
	var user string
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate and store credentials in the OS keyring (or local credentials file)",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, _ := config.Load()
			if flagServer != "" {
				cfg.Server = flagServer
			}
			if cfg.Server == "" {
				return fmt.Errorf("--server is required on first login")
			}
			if user != "" {
				cfg.User = user
			}
			if cfg.User == "" {
				return fmt.Errorf("--user is required (the Synology account name)")
			}
			if flagSpace != "" {
				cfg.DefaultSpace = strings.ToLower(flagSpace)
			}

			pw, err := promptPassword(fmt.Sprintf("Password for %s@%s: ", cfg.User, cfg.Server))
			if err != nil {
				return err
			}

			client, err := api.NewClient(cfg.Server, resolveSpace(cfg))
			if err != nil {
				return err
			}
			if cfg.WebAPIRoot != "" {
				client.WebAPIRoot = cfg.WebAPIRoot
			}
			if err := client.Login(api.Credentials{Account: cfg.User, Passwd: pw, OTPCode: flagOTP}); err != nil {
				return err
			}

			host := hostOf(cfg.Server)
			if err := config.SetPassword(host, pw); err != nil {
				return fmt.Errorf("saving password to %s: %w", config.StoreDescription(), err)
			}
			sid, tok := client.Session()
			if err := config.SetSession(host, config.Session{SID: sid, SynoToken: tok}); err != nil {
				return fmt.Errorf("caching session: %w", err)
			}
			if err := config.Save(cfg); err != nil {
				return err
			}
			fmt.Printf("Logged in to %s as %s. Credentials stored in %s.\n", cfg.Server, cfg.User, config.StoreDescription())
			if config.UsingFileStore() {
				fmt.Fprintln(os.Stderr, "note: no OS keyring available; credentials are stored unencrypted in that file (mode 0600)")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&user, "user", "", "Synology account name")
	return cmd
}

func newLogoutCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Invalidate the session and remove stored credentials",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			server, err := resolveServer(cfg)
			if err != nil {
				return err
			}
			host := hostOf(server)
			if client, err := newAuthedClient(); err == nil {
				_ = client.Logout()
			}
			config.Clear(host)
			fmt.Printf("Logged out; stored credentials for %s removed from %s.\n", host, config.StoreDescription())
			return nil
		},
	}
}

func newWhoamiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Validate the current session",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			name, err := client.Whoami()
			if err != nil {
				return fmt.Errorf("session invalid: %w", err)
			}
			cfg, _ := config.Load()
			if name == "" {
				name = cfg.User
			}
			fmt.Printf("Authenticated as %s on %s (space: %s)\n", name, cfg.Server, resolveSpace(cfg))
			return nil
		},
	}
}

// promptPassword reads a password without echo, falling back to a plain read when not a TTY.
func promptPassword(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	if term.IsTerminal(int(syscall.Stdin)) {
		b, err := term.ReadPassword(int(syscall.Stdin))
		fmt.Fprintln(os.Stderr)
		return strings.TrimSpace(string(b)), err
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimSpace(line), err
}
