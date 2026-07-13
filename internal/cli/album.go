package cli

import (
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/lbsfilm/syphocli/internal/api"
	"github.com/spf13/cobra"
)

func newAlbumCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "album",
		Short: "List, create, rename, delete and inspect albums",
	}
	cmd.AddCommand(
		newAlbumListCmd(),
		newAlbumInfoCmd(),
		newAlbumCreateCmd(),
		newAlbumRenameCmd(),
		newAlbumDeleteCmd(),
		newAlbumAddCmd(),
	)
	return cmd
}

// resolveAlbum picks an album from an explicit --id or a positional name argument.
func resolveAlbum(client *api.Client, id int, name string) (api.Album, error) {
	if id != 0 {
		return client.GetAlbum(id)
	}
	if name == "" {
		return api.Album{}, fmt.Errorf("provide an album name or --id")
	}
	return client.FindAlbum(name)
}

func newAlbumListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List albums in the current space",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			albums, err := client.ListAlbums()
			if err != nil {
				return err
			}
			if flagJSON {
				return printJSON(albums)
			}
			w := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME\tITEMS\tSHARED\tLINK")
			for _, a := range albums {
				link := ""
				if a.Passphrase != "" {
					link = client.ShareURL(a.Passphrase)
				}
				fmt.Fprintf(w, "%d\t%s\t%d\t%v\t%s\n", a.ID, a.Name, a.ItemCount, a.Shared || a.Passphrase != "", link)
			}
			return w.Flush()
		},
	}
}

func newAlbumInfoCmd() *cobra.Command {
	var id int
	cmd := &cobra.Command{
		Use:   "info [NAME]",
		Short: "Show details for one album",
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
			if flagJSON {
				return printJSON(album)
			}
			fmt.Printf("ID:        %d\n", album.ID)
			fmt.Printf("Name:      %s\n", album.Name)
			fmt.Printf("Items:     %d\n", album.ItemCount)
			fmt.Printf("Shared:    %v\n", album.Shared || album.Passphrase != "")
			if album.Passphrase != "" {
				fmt.Printf("Link:      %s\n", client.ShareURL(album.Passphrase))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	return cmd
}

func newAlbumCreateCmd() *cobra.Command {
	var (
		fromFolder string
		itemIDs    []int
	)
	cmd := &cobra.Command{
		Use:   "create NAME",
		Short: "Create a normal album, optionally seeded with items",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			ids := itemIDs
			if fromFolder != "" {
				folderID, err := client.EnsureFolderPath(fromFolder)
				if err != nil {
					return err
				}
				items, err := client.ListItems(folderID, 0, 5000)
				if err != nil {
					return err
				}
				for _, it := range items {
					ids = append(ids, it.ID)
				}
				if len(ids) == 0 {
					return fmt.Errorf("no items found in folder %s", fromFolder)
				}
			}
			album, err := client.CreateAlbum(args[0], ids)
			if err != nil {
				return err
			}
			fmt.Printf("Created album %q (id %d) with %d item(s).\n", album.Name, album.ID, len(ids))
			return nil
		},
	}
	cmd.Flags().StringVar(&fromFolder, "from-folder", "", "seed the album with all items in this folder path")
	cmd.Flags().IntSliceVar(&itemIDs, "item-id", nil, "seed the album with these item ids")
	return cmd
}

func newAlbumRenameCmd() *cobra.Command {
	var id int
	cmd := &cobra.Command{
		Use:   "rename [NAME] NEW_NAME",
		Short: "Rename an album",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			var oldName, newName string
			if id != 0 {
				if len(args) != 1 {
					return fmt.Errorf("with --id, pass exactly one argument: NEW_NAME")
				}
				newName = args[0]
			} else {
				if len(args) != 2 {
					return fmt.Errorf("pass NAME and NEW_NAME (or use --id NEW_NAME)")
				}
				oldName, newName = args[0], args[1]
			}
			album, err := resolveAlbum(client, id, oldName)
			if err != nil {
				return err
			}
			if err := client.RenameAlbum(album.ID, newName); err != nil {
				return err
			}
			fmt.Printf("Renamed album %d to %q.\n", album.ID, newName)
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	return cmd
}

func newAlbumDeleteCmd() *cobra.Command {
	var (
		id  int
		yes bool
	)
	cmd := &cobra.Command{
		Use:   "delete [NAME]",
		Short: "Delete an album",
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
			if !yes && !confirm(fmt.Sprintf("Delete album %q (id %d)?", album.Name, album.ID)) {
				fmt.Println("Aborted.")
				return nil
			}
			if err := client.DeleteAlbum(album.ID); err != nil {
				return err
			}
			fmt.Printf("Deleted album %q (id %d).\n", album.Name, album.ID)
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}

func newAlbumAddCmd() *cobra.Command {
	var (
		id      int
		name    string
		itemIDs []int
	)
	cmd := &cobra.Command{
		Use:   "add [NAME] --item-id ID...",
		Short: "Add existing items to an album",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			if len(itemIDs) == 0 {
				return fmt.Errorf("provide at least one --item-id")
			}
			target := name
			if target == "" {
				target = first(args)
			}
			album, err := resolveAlbum(client, id, target)
			if err != nil {
				return err
			}
			if err := client.AddItemsToAlbum(album.ID, itemIDs); err != nil {
				return err
			}
			fmt.Printf("Added %d item(s) to album %q (id %d).\n", len(itemIDs), album.Name, album.ID)
			return nil
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "album id")
	cmd.Flags().StringVar(&name, "name", "", "album name (alternative to positional arg)")
	cmd.Flags().IntSliceVar(&itemIDs, "item-id", nil, "item ids to add")
	return cmd
}

func first(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

// confirm asks a yes/no question on stderr.
func confirm(prompt string) bool {
	fmt.Fprintf(os.Stderr, "%s [y/N] ", prompt)
	var resp string
	fmt.Scanln(&resp)
	return resp == "y" || resp == "Y" || resp == "yes"
}
