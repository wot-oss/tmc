package cmd

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	"github.com/wot-oss/tmc/internal/app/cli"
)

var indexCmd = &cobra.Command{
	Use:   "index",
	Short: "Refresh repository indexes",
	Long: `Refresh the internal indexes of all enabled repositories, or of the repository selected by --directory or --repo.
HTTP repositories are skipped as they are read-only.`,
	Run:  executeRefreshIndex,
	Args: cobra.NoArgs,
}

func init() {
	RootCmd.AddCommand(indexCmd)
	AddRepoConstraintFlags(indexCmd)
}

func executeRefreshIndex(cmd *cobra.Command, _ []string) {
	spec := RepoSpecFromFlags(cmd)

	err := cli.Index(context.Background(), spec)
	if err != nil {
		cli.Stderrf("index failed")
		os.Exit(1)
	}
}
