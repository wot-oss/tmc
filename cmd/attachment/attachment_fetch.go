package repo

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	"github.com/wot-oss/tmc/cmd"
	"github.com/wot-oss/tmc/cmd/completion"
	"github.com/wot-oss/tmc/internal/app/cli"
)

var attachmentFetchCmd = &cobra.Command{
	Use:   "fetch <identifier> <filename> -t <type>",
	Short: "Fetch an attachment",
	Long: `Fetch an attachment to a TM name or a TM ID.

The --concat flag can be used to fetch a concatenation of the attachment to a TM name and 
all homonymous attachments to TMs with this TM name. This can be used, for example, to produce a single README.md or 
CHANGELOG.md file from snippets attached to each TM ID.
Applied to a TM ID --concat flag has no effect.
Concatenating non-text-based attachments is unlikely to produce useful results.  
`,
	Args: cobra.ExactArgs(2),
	Run:  attachmentFetch,
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		var comps []string
		switch len(args) {
		case 0:
			return completion.CompleteTMNamesOrIds(cmd, args, toComplete)
		case 1:
			return completion.CompleteAttachmentNames(cmd, args, toComplete)
		default:
			comps = cobra.AppendActiveHelp(comps, "This command does not take any more arguments")
			return comps, cobra.ShellCompDirectiveNoFileComp
		}
	},
}

func attachmentFetch(command *cobra.Command, args []string) {
	spec := cmd.RepoSpecFromFlags(command)

	concat, _ := command.Flags().GetBool("concat")
	outputPath := command.Flag("output").Value.String()
	attTypeStr := command.Flag("type").Value.String()
	attType, err := parseAttachmentType(attTypeStr)
	if err != nil {
		cli.Stderrf("%v", err)
		os.Exit(1)
	}
	err = cli.AttachmentFetch(context.Background(), spec, args[0], attType, args[1], concat, outputPath)
	if err != nil {
		cli.Stderrf("attachment fetch failed")
		os.Exit(1)
	}
}

func init() {
	cmd.AddRepoDisambiguatorFlags(attachmentFetchCmd)
	attachmentCmd.AddCommand(attachmentFetchCmd)
	attachmentFetchCmd.Flags().BoolP("concat", "c", false, "Fetch a concatenation of the attachment to a TM name and homonymous attachments to all versions of the same")
	attachmentFetchCmd.Flags().StringP("output", "o", "", "Write the fetched attachment to output folder instead of stdout")
	attachmentFetchCmd.Flags().StringP("type", "t", "", "Type of attachment container: id, name, author, manufacturer")
	if err := attachmentFetchCmd.MarkFlagRequired("type"); err != nil {
		panic(err)
	}
	_ = attachmentFetchCmd.MarkFlagDirname("output")

}
