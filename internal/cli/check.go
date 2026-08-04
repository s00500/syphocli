package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/s00500/syphocli/internal/api"
	"github.com/spf13/cobra"
)

func newCheckCmd() *cobra.Command {
	var (
		folder string
		quiet  bool
	)
	cmd := &cobra.Command{
		Use:   "check PATH",
		Short: "Check which local files are already present in a Synology Photos folder",
		Long: `Compare local files against items already in a Synology Photos folder and report
which local files are missing on the remote (not yet uploaded), which are present
(matching filename and, when available, file size), and which remote items have no
local counterpart.

The remote folder is walked recursively, so date-bucketed subfolders (YYYY/MM) created
by the upload API are flattened for the comparison.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			localPath := args[0]

			files, err := collectFiles([]string{localPath}, true)
			if err != nil {
				return err
			}
			if len(files) == 0 {
				return fmt.Errorf("no uploadable files found in %s", localPath)
			}

			client, err := newAuthedClient()
			if err != nil {
				return err
			}

			folderID, err := client.ResolveFolderPath(folder)
			if err != nil {
				return fmt.Errorf("resolve remote folder %q: %w", folder, err)
			}

			remoteItems, err := client.ListItemsRecursive(folderID)
			if err != nil {
				return err
			}

			// Index remote items by base filename. Synology stores filenames per-folder,
			// so collisions across date buckets are possible; keep a slice of candidates.
			remoteByName := make(map[string][]api.Item, len(remoteItems))
			for _, it := range remoteItems {
				name := it.Filename
				if name == "" {
					continue
				}
				remoteByName[name] = append(remoteByName[name], it)
			}

			type fileResult struct {
				Path       string `json:"path"`
				Name       string `json:"name"`
				Status     string `json:"status"` // present | missing | size-mismatch
				LocalSize  int64  `json:"local_size"`
				RemoteSize int64  `json:"remote_size,omitempty"`
			}

			var present, missing, sizeMismatch []fileResult
			for _, f := range files {
				name := filepath.Base(f)
				var localSize int64
				if info, err := os.Stat(f); err == nil {
					localSize = info.Size()
				}
				cands, ok := remoteByName[name]
				if !ok || len(cands) == 0 {
					missing = append(missing, fileResult{Path: f, Name: name, Status: "missing", LocalSize: localSize})
					continue
				}
				// Pick the candidate whose size matches if any; otherwise first.
				chosen := cands[0]
				sizeMatch := false
				for _, c := range cands {
					if c.Filesize > 0 && c.Filesize == localSize {
						chosen = c
						sizeMatch = true
						break
					}
				}
				if chosen.Filesize > 0 && !sizeMatch && chosen.Filesize != localSize {
					sizeMismatch = append(sizeMismatch, fileResult{Path: f, Name: name, Status: "size-mismatch", LocalSize: localSize, RemoteSize: chosen.Filesize})
					continue
				}
				present = append(present, fileResult{Path: f, Name: name, Status: "present", LocalSize: localSize, RemoteSize: chosen.Filesize})
			}

			// Extras: remote items whose filename had no local counterpart.
			localNames := make(map[string]bool, len(files))
			for _, f := range files {
				localNames[filepath.Base(f)] = true
			}
			var extras []api.Item
			for _, it := range remoteItems {
				if it.Filename == "" || localNames[it.Filename] {
					continue
				}
				extras = append(extras, it)
			}
			sort.Slice(extras, func(i, j int) bool { return extras[i].Filename < extras[j].Filename })

			if flagJSON {
				out := map[string]any{
					"folder":        folder,
					"local_count":   len(files),
					"remote_count":  len(remoteItems),
					"present":       len(present),
					"missing":       len(missing),
					"size_mismatch": len(sizeMismatch),
					"extras":        len(extras),
					"items": map[string]any{
						"missing":       missing,
						"size_mismatch": sizeMismatch,
						"present":       present,
						"extras":        extras,
					},
				}
				return printJSON(out)
			}

			fmt.Printf("Folder: %s\n", folder)
			fmt.Printf("Local files: %d   Remote items: %d\n", len(files), len(remoteItems))
			fmt.Printf("Present: %d   Missing: %d   Size mismatch: %d   Extra on remote: %d\n",
				len(present), len(missing), len(sizeMismatch), len(extras))
			fmt.Println(strings.Repeat("-", 60))

			if len(missing) > 0 {
				if !quiet {
					fmt.Printf("\nMissing on remote (%d):\n", len(missing))
					for _, r := range missing {
						fmt.Printf("  ✗ %s  (%s)\n", r.Name, humanSize(r.LocalSize))
					}
				} else {
					fmt.Printf("\nMissing on remote: %d file(s)\n", len(missing))
				}
			}
			if len(sizeMismatch) > 0 {
				fmt.Printf("\nSize mismatch (%d):\n", len(sizeMismatch))
				for _, r := range sizeMismatch {
					fmt.Printf("  ~ %s  (local %s vs remote %s)\n", r.Name, humanSize(r.LocalSize), humanSize(r.RemoteSize))
				}
			}
			if len(extras) > 0 {
				if !quiet {
					fmt.Printf("\nOnly on remote (%d):\n", len(extras))
					for _, it := range extras {
						fmt.Printf("  + %s  (%s)\n", it.Filename, humanSize(it.Filesize))
					}
				} else {
					fmt.Printf("\nOnly on remote: %d item(s)\n", len(extras))
				}
			}
			if len(missing) == 0 && len(sizeMismatch) == 0 {
				fmt.Println("\nAll local files are present on the remote.")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "Synology Photos folder path to compare against (required)")
	cmd.Flags().BoolVarP(&quiet, "quiet", "q", false, "only show counts, not individual file names")
	_ = cmd.MarkFlagRequired("folder")
	return cmd
}

// humanSize renders a byte count as a short human-readable string.
func humanSize(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%dB", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%cB", float64(b)/float64(div), "KMGTPE"[exp])
}
