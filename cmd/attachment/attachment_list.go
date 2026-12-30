package repo

import (
	"context"
	"os"

	"github.com/spf13/cobra"

	"github.com/wot-oss/tmc/cmd"
	"github.com/wot-oss/tmc/cmd/completion"
	"github.com/wot-oss/tmc/internal/app/cli"
	"github.com/wot-oss/tmc/internal/commands"
	"github.com/wot-oss/tmc/internal/model"
)

var attachmentListCmd = &cobra.Command{
	Use:   "list <identifier> -t <type>",
	Short: "List attachments",
	Long:  `List attachments to given inventory TM name or id`,
	Args:  cobra.ExactArgs(1),
	Run:   attachmentList,
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		var comps []string
		switch len(args) {
		case 0:
			return completion.CompleteTMNamesOrIds(cmd, args, toComplete)
		default:
			comps = cobra.AppendActiveHelp(comps, "This command does not take any more arguments")
			return comps, cobra.ShellCompDirectiveNoFileComp
		}
	},
}

func attachmentList(command *cobra.Command, args []string) {
	spec := cmd.RepoSpecFromFlags(command)
	format := command.Flag("format").Value.String()
	attTypeStr := command.Flag("type").Value.String()
	attType, err := parseAttachmentType(attTypeStr)
	if err != nil {
		cli.Stderrf("%v", err)
		os.Exit(1)
	}

	err = cli.AttachmentList(context.Background(), spec, args[0], attType, format)
	if err != nil {
		cli.Stderrf("attachment list failed")
		os.Exit(1)
	}
}

func ListAttachments(ctx context.Context, spec model.RepoSpec, identifier string, ref model.AttachmentContainerRef) ([]model.FoundAttachment, error) {
	return commands.ListAttachments(ctx, spec, identifier, ref)
}

func init() {
	cmd.AddRepoDisambiguatorFlags(attachmentListCmd)
	cmd.AddOutputFormatFlag(attachmentListCmd)
	attachmentListCmd.Flags().StringP("type", "t", "", "Type of attachment container: id, name, author, manufacturer")
	if err := attachmentListCmd.MarkFlagRequired("type"); err != nil {
		panic(err)
	}
	attachmentCmd.AddCommand(attachmentListCmd)
}
