// Command syphocli is a command-line client for Synology Photos: upload photos,
// manage albums, and control share links from the terminal.
package main

import (
	"fmt"
	"os"

	"github.com/lbsfilm/syphocli/internal/cli"
)

func main() {
	if err := cli.NewRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
