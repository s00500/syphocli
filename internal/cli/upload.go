package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/lbsfilm/syphocli/internal/api"
	"github.com/spf13/cobra"
)

// imageExts are the extensions we consider uploadable when walking directories.
var imageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".heic": true,
	".heif": true, ".webp": true, ".tif": true, ".tiff": true, ".bmp": true,
	".dng": true, ".raw": true, ".arw": true, ".cr2": true, ".cr3": true, ".nef": true,
	".mp4": true, ".mov": true, ".m4v": true, ".avi": true, ".mkv": true, ".3gp": true,
}

func newUploadCmd() *cobra.Command {
	var (
		folder      string
		duplicate   string
		albumName   string
		albumID     int
		createAlbum bool
		recursive   bool
	)
	cmd := &cobra.Command{
		Use:   "upload FILE...",
		Short: "Upload photos/videos, optionally into a folder and/or album",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch duplicate {
			case "ignore", "rename", "overwrite":
			default:
				return fmt.Errorf("--duplicate must be ignore|rename|overwrite")
			}

			client, err := newAuthedClient()
			if err != nil {
				return err
			}

			files, err := collectFiles(args, recursive)
			if err != nil {
				return err
			}
			if len(files) == 0 {
				return fmt.Errorf("no uploadable files found")
			}

			var itemIDs []int
			for _, f := range files {
				id, err := client.UploadFile(f, folder, duplicate)
				if err != nil {
					fmt.Fprintf(os.Stderr, "  ✗ %s: %v\n", filepath.Base(f), err)
					continue
				}
				if id > 0 {
					itemIDs = append(itemIDs, id)
				}
				fmt.Printf("  ✓ %s\n", filepath.Base(f))
			}
			fmt.Printf("Uploaded %d/%d file(s)%s.\n", len(itemIDs), len(files), folderNote(folder))

			// Optionally place uploaded items into an album.
			if albumName == "" && albumID == 0 {
				return nil
			}
			if len(itemIDs) == 0 {
				return fmt.Errorf("no item ids returned (likely duplicate=ignore); cannot update album")
			}
			return attachToAlbum(client, albumName, albumID, createAlbum, itemIDs)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "destination folder path within the space (e.g. /2026/trip)")
	cmd.Flags().StringVar(&duplicate, "duplicate", "ignore", "duplicate handling: ignore|rename|overwrite")
	cmd.Flags().StringVar(&albumName, "album", "", "add uploaded items to this album (by name)")
	cmd.Flags().IntVar(&albumID, "album-id", 0, "add uploaded items to this album (by id)")
	cmd.Flags().BoolVar(&createAlbum, "create-album", false, "create the album if it does not exist")
	cmd.Flags().BoolVar(&recursive, "recursive", false, "recurse into directories")
	return cmd
}

func attachToAlbum(client *api.Client, name string, id int, create bool, itemIDs []int) error {
	if id != 0 {
		if err := client.AddItemsToAlbum(id, itemIDs); err != nil {
			return err
		}
		fmt.Printf("Added %d item(s) to album %d.\n", len(itemIDs), id)
		return nil
	}
	album, err := client.FindAlbum(name)
	if err != nil {
		if !create {
			return fmt.Errorf("%w (use --create-album to create it)", err)
		}
		created, cErr := client.CreateAlbum(name, itemIDs)
		if cErr != nil {
			return cErr
		}
		fmt.Printf("Created album %q (id %d) with %d item(s).\n", name, created.ID, len(itemIDs))
		return nil
	}
	if err := client.AddItemsToAlbum(album.ID, itemIDs); err != nil {
		return err
	}
	fmt.Printf("Added %d item(s) to album %q (id %d).\n", len(itemIDs), album.Name, album.ID)
	return nil
}

// collectFiles expands the given paths into a sorted list of uploadable files.
func collectFiles(paths []string, recursive bool) ([]string, error) {
	var out []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			out = append(out, p)
			continue
		}
		if !recursive {
			entries, err := os.ReadDir(p)
			if err != nil {
				return nil, err
			}
			for _, e := range entries {
				if !e.IsDir() && uploadable(e.Name()) {
					out = append(out, filepath.Join(p, e.Name()))
				}
			}
			continue
		}
		err = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && uploadable(path) {
				out = append(out, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

func uploadable(name string) bool {
	return imageExts[strings.ToLower(filepath.Ext(name))]
}

func folderNote(folder string) string {
	if folder == "" {
		return ""
	}
	return fmt.Sprintf(" into %s", folder)
}
