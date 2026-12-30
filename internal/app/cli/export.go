package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/wot-oss/tmc/internal/commands"
	"github.com/wot-oss/tmc/internal/model"
)

func Export(ctx context.Context, repo model.RepoSpec, search *model.Filters, outputPath string, restoreId bool, withAttachments bool, format string) error {
	if !IsValidOutputFormat(format) {
		Stderrf("%v", ErrInvalidOutputFormat)
		return ErrInvalidOutputFormat
	}
	if len(outputPath) == 0 {
		Stderrf("requires output target folder --output")
		return errors.New("--output not provided")
	}

	f, err := os.Stat(outputPath)
	if f != nil && !f.IsDir() {
		Stderrf("output target folder --output is not a folder")
		return errors.New("output target folder --output is not a folder")
	}
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("could not inspect output target folder: %w", err)
	}

	fsTarget, err := commands.NewFileSystemExportTarget(outputPath)
	if err != nil {
		Stderrf("Error listing: %v", err)
		return err
	}

	cmdResults, cmdErr := commands.ExportThingModels(ctx, repo, search, fsTarget, restoreId, withAttachments)

	var totalRes []OperationResult
	for _, cr := range cmdResults {
		opType := opResultOK
		text := ""
		if cr.Error != nil {
			opType = opResultErr
			text = cr.Error.Error()
		}
		totalRes = append(totalRes, OperationResult{
			Type:       opType,
			ResourceId: cr.ResourceId,
			Text:       text,
		})
	}

	switch format {
	case OutputFormatJSON:
		printJSON(totalRes)
	case OutputFormatPlain:
		for _, res := range totalRes {
			fmt.Println(res)
		}
	}

	if cmdErr != nil {
		Stderrf("Error during export: %v", cmdErr)
		return cmdErr
	}

	return nil
}
