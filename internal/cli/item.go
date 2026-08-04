package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newItemCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "item",
		Short: "Manage photo and video items",
	}
	cmd.AddCommand(newItemDeleteCmd())
	return cmd
}

func newItemDeleteCmd() *cobra.Command {
	var (
		ids []int
		yes bool
	)
	cmd := &cobra.Command{
		Use:   "delete --id ID...",
		Short: "Delete photo or video items",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(ids) == 0 {
				return fmt.Errorf("provide at least one --id")
			}
			if !yes && !confirm(fmt.Sprintf("Delete %d item(s): %v?", len(ids), ids)) {
				fmt.Println("Aborted.")
				return nil
			}
			client, err := newAuthedClient()
			if err != nil {
				return err
			}
			if err := client.DeleteItems(ids); err != nil {
				return err
			}
			fmt.Printf("Deleted %d item(s).\n", len(ids))
			return nil
		},
	}
	cmd.Flags().IntSliceVar(&ids, "id", nil, "item ids to delete")
	cmd.Flags().BoolVar(&yes, "yes", false, "skip confirmation")
	return cmd
}
