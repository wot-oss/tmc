package repo

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/wot-oss/tmc/cmd"
	"github.com/wot-oss/tmc/cmd/completion"
	"github.com/wot-oss/tmc/internal/app/cli"
)

var attachmentImportCmd = &cobra.Command{
	Use:   "import <identifier> <filename> -t <type>",
	Short: "Import an attachment",
	Long:  `Add or replace an attachment`,
	Args:  cobra.ExactArgs(2),
	Run:   attachmentImport,
	ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		var comps []string
		switch len(args) {
		case 0:
			return completion.CompleteTMNamesOrIds(cmd, args, toComplete)
		case 1:
			return comps, cobra.ShellCompDirectiveDefault
		default:
			comps = cobra.AppendActiveHelp(comps, "This command does not take any more arguments")
			return comps, cobra.ShellCompDirectiveNoFileComp
		}
	},
}

func attachmentImport(command *cobra.Command, args []string) {
	spec := cmd.RepoSpecFromFlags(command)
	mediaType := command.Flag("media-type").Value.String()
	name := command.Flag("name").Value.String()
	force, _ := command.Flags().GetBool("force")
	attTypeStr := command.Flag("type").Value.String()
	attType, err := parseAttachmentType(attTypeStr)
	if err != nil {
		cli.Stderrf("%v", err)
		os.Exit(1)
	}
	err = cli.AttachmentImport(context.Background(), spec, args[0], attType, args[1], name, mediaType, force)
	if err != nil {
		cli.Stderrf("attachment import failed")
		os.Exit(1)
	}
}

func parseAttachmentType(s string) (cli.AttachmentContainerType, error) {
	switch s {
	case "id":
		return cli.AttachmentTypeTMID, nil
	case "name":
		return cli.AttachmentTypeTMName, nil
	case "author":
		return cli.AttachmentTypeAuthor, nil
	case "manufacturer":
		return cli.AttachmentTypeManufacturer, nil
	default:
		return cli.AttachmentTypeInvalid, fmt.Errorf("invalid type: %s, must be one of id, name, author, manufacturer", s)
	}
}

func init() {
	attachmentCmd.AddCommand(attachmentImportCmd)
	cmd.AddRepoDisambiguatorFlags(attachmentImportCmd)
	attachmentImportCmd.Flags().StringP("media-type", "m", "", "Media type of the attachment. Guessed automatically, if the flag is not set.")
	attachmentImportCmd.Flags().StringP("name", "n", "", "Use this name for the attachment instead of the original file name")
	attachmentImportCmd.Flags().Bool("force", false, `Force import, even if there is conflict with existing attachment.`)
	attachmentImportCmd.Flags().StringP("type", "t", "", "Type of attachment container: id, name, author, manufacturer")
	if err := attachmentImportCmd.MarkFlagRequired("type"); err != nil {
		panic(err)
	}
}
