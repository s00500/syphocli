package cli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/lbsfilm/syphocli/internal/api"
	"github.com/spf13/cobra"
)

func newShareCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "share",
		Short: "Create, inspect, update and revoke album share links",
	}
	cmd.AddCommand(
		newShareCreateCmd(),
		newShareListCmd(),
		newShareInfoCmd(),
		newShareUpdateCmd(),
		newShareRevokeCmd(),
	)
	return cmd
}

func newShareCreateCmd() *cobra.Command {
	var (
		id       int
		password string
		expire   string
	)
	cmd := &cobra.Command{
		Use:   "create [NAME]",
		Short: "Enable a public share link for an album",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			album, err := resolveAlbum(client, id, first(args))
			if err != nil {
				return err
			}
			passphrase, err := client.ShareAlbum(album.ID, api.ShareOptions{Password: password, Expiration: expire})
			if err != nil {
				return err
			}
			url := client.ShareURL(passphrase)
			if flagJSON {
				return printJSON(map[string]string{"passphrase": passphrase, "url": url})
			}
			fmt.Printf("Share link for %q:\n%s\n", album.Name, url)
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	cmd.Flags().StringVar(&password, "password", "", "protect the link with a password")
	cmd.Flags().StringVar(&expire, "expire", "", "expiration (epoch seconds; 0 = never)")
	return cmd
}

func newShareListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List albums that currently have a share link",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			albums, err := client.ListAlbums()
			if err != nil {
				return err
			}
			var shared []api.Album
			for _, a := range albums {
				if a.Passphrase != "" || a.Shared {
					shared = append(shared, a)
				}
			}
			if flagJSON {
				return printJSON(shared)
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME\tLINK")
			for _, a := range shared {
				fmt.Fprintf(w, "%d\t%s\t%s\n", a.ID, a.Name, client.ShareURL(a.Passphrase))
			}
			return w.Flush()
		},
	}
}

func newShareInfoCmd() *cobra.Command {
	var id int
	cmd := &cobra.Command{
		Use:   "info [NAME]",
		Short: "Show the share link and settings for an album",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			album, err := resolveAlbum(client, id, first(args))
			if err != nil {
				return err
			}
			if album.Passphrase == "" {
				return fmt.Errorf("album %q has no active share link", album.Name)
			}
			if flagJSON {
				return printJSON(map[string]string{
					"passphrase": album.Passphrase,
					"url":        client.ShareURL(album.Passphrase),
				})
			}
			fmt.Printf("Album:      %s (id %d)\n", album.Name, album.ID)
			fmt.Printf("Passphrase: %s\n", album.Passphrase)
			fmt.Printf("Link:       %s\n", client.ShareURL(album.Passphrase))
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	return cmd
}

func newShareUpdateCmd() *cobra.Command {
	var (
		id       int
		password string
		expire   string
	)
	cmd := &cobra.Command{
		Use:   "update [NAME]",
		Short: "Update password/expiration of an album's share link",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if password == "" && expire == "" {
				return fmt.Errorf("nothing to update; pass --password and/or --expire")
			}
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			album, err := resolveAlbum(client, id, first(args))
			if err != nil {
				return err
			}
			if album.Passphrase == "" {
				return fmt.Errorf("album %q has no active share link; run `share create` first", album.Name)
			}
			if err := client.UpdateShare(album.Passphrase, api.ShareOptions{Password: password, Expiration: expire}); err != nil {
				return err
			}
			fmt.Printf("Updated share link for %q.\n", album.Name)
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	cmd.Flags().StringVar(&password, "password", "", "new link password")
	cmd.Flags().StringVar(&expire, "expire", "", "expiration (epoch seconds; 0 = never)")
	return cmd
}

func newShareRevokeCmd() *cobra.Command {
	var (
		id  int
		yes bool
	)
	cmd := &cobra.Command{
		Use:   "revoke [NAME]",
		Short: "Disable an album's public share link",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			album, err := resolveAlbum(client, id, first(args))
			if err != nil {
				return err
			}
			if !yes && !confirm(fmt.Sprintf("Revoke share link for %q (id %d)?", album.Name, album.ID)) {
				fmt.Println("Aborted.")
				return nil
			}
			if err := client.UnshareAlbum(album.ID); err != nil {
				return err
			}
			fmt.Printf("Revoked share link for %q.\n", album.Name)
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}
