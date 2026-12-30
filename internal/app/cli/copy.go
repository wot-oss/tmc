package cli

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/wot-oss/tmc/internal/commands"
	"github.com/wot-oss/tmc/internal/model"
	"github.com/wot-oss/tmc/internal/repos"
)

func Copy(ctx context.Context, repo model.RepoSpec, toRepo model.RepoSpec, search *model.Filters, opts repos.ImportOptions, format string) error {
	if !IsValidOutputFormat(format) {
		Stderrf("%v", ErrInvalidOutputFormat)
		return ErrInvalidOutputFormat
	}
	if repo.RepoName() == toRepo.RepoName() && repo.Dir() == toRepo.Dir() {
		Stderrf("Source repo cannot be the same as target")
		return ErrInvalidArgs
	}
	_, err := repos.Get(repo) // ensure that source repo is unambiguous
	if err != nil {
		Stderrf("Could not initialize a source repo instance for %s: %v\ncheck config", repo, err)
		return err
	}
	target, err := repos.Get(toRepo)
	if err != nil {
		Stderrf("Could not initialize a target repo instance for %s: %v\ncheck config", toRepo, err)
		return err
	}

	searchResult, err, errs := commands.List(ctx, repo, search)
	if err != nil {
		Stderrf("Error listing: %v", err)
		return err
	}

	vc := 0
	ac := 0
	for _, m := range searchResult.Entries {
		vc += len(m.Versions)
		ac += len(m.Attachments)
		for _, v := range m.Versions {
			ac += len(v.Attachments)
		}
	}

	if format == OutputFormatPlain {
		fmt.Printf("Copying %d ThingModels with %d versions and %d attachments...\n", len(searchResult.Entries), vc, ac)
	}

	totalRes, copiedIDs, copyErr := copyEntries(ctx, searchResult.Entries, target, opts)
	if err == nil {
		err = copyErr
	}

	if err == nil && len(errs) > 0 {
		err = errs[0]
	}

	return finishCopy(ctx, target, copiedIDs, totalRes, format, errs, err)
}

func finishCopy(ctx context.Context, target repos.Repo, copiedIDs []string, results []OperationResult, format string, errs []*repos.RepoAccessError, err error) error {
	if len(copiedIDs) > 0 {
		_, _, _, _, indexErr := target.Index(ctx, copiedIDs...)
		if indexErr != nil {
			Stderrf("Cannot update index: %v", indexErr)
			return indexErr
		}
	}

	switch format {
	case OutputFormatJSON:
		printJSON(results)
	case OutputFormatPlain:
		for _, res := range results {
			fmt.Println(res)
		}
	}
	printErrs("Errors occurred while listing TMs for export:", errs)

	return err
}

func copyEntries(ctx context.Context, entries []model.FoundEntry, target repos.Repo, opts repos.ImportOptions) ([]OperationResult, []string, error) {
	var results []OperationResult
	var copiedIDs []string
	var firstErr error
	for _, entry := range entries {
		for _, version := range entry.Versions {
			select {
			case <-ctx.Done():
				return results, copiedIDs, ctx.Err()
			default:
			}
			versionResults, copiedID, err := copyVersion(ctx, entry, version, target, opts)
			results = append(results, versionResults...)
			if copiedID != "" {
				copiedIDs = append(copiedIDs, copiedID)
			}
			if firstErr == nil {
				firstErr = err
			}
		}
		if len(entry.Attachments) > 0 {
			source := entry.FoundIn
			if len(entry.Versions) > 0 {
				source = entry.Versions[0].FoundIn
			}
			spec := model.NewSpecFromFoundSource(source)
			attachmentResults, err := copyAttachments(ctx, spec, target, model.NewTMNameAttachmentContainerRef(entry.Name), entry.Attachments, opts.Force, opts.IgnoreExisting)
			results = append(results, attachmentResults...)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return results, copiedIDs, firstErr
}

func copyVersion(ctx context.Context, entry model.FoundEntry, version model.FoundVersion, target repos.Repo, opts repos.ImportOptions) ([]OperationResult, string, error) {
	res, copyErr := copyThingModel(ctx, version, target, opts)
	var conflict *repos.ErrTMIDConflict
	if copyErr != nil && !errors.As(copyErr, &conflict) {
		err := fmt.Errorf("couldn't copy TM %s: %w", version.TMID, copyErr)
		return []OperationResult{{opResultErr, version.TMID, err.Error()}}, "", err
	}

	var results []OperationResult
	copiedID := ""
	if conflict != nil {
		results = append(results, OperationResult{opResultErr, version.TMID, fmt.Sprintf("already exists as %s", conflict.ExistingId)})
		if opts.IgnoreExisting {
			copyErr = nil
		} else {
			copyErr = conflict
		}
	} else {
		copiedID = res.TmID
		if _, _, _, _, err := target.Index(ctx, res.TmID); err != nil {
			results = append(results, OperationResult{opResultErr, res.TmID, "could not update index"})
			return results, copiedID, err
		}
		switch res.Type {
		case repos.ImportResultWarning:
			warn := res.Message
			var versionConflict *repos.ErrTMIDConflict
			if errors.As(res.Err, &versionConflict) {
				warn = fmt.Sprintf("TM's version and timestamp clash with existing one %s", versionConflict.ExistingId)
			}
			results = append(results, OperationResult{opResultWarn, version.TMID, fmt.Sprintf("copied as %s with warning: %s", res.TmID, warn)})
		case repos.ImportResultOK:
			results = append(results, OperationResult{opResultOK, res.TmID, ""})
		}
	}

	spec := model.NewSpecFromFoundSource(entry.FoundIn)
	attachmentResults, attachmentErr := copyAttachments(ctx, spec, target, model.NewTMIDAttachmentContainerRef(version.TMID), version.Attachments, opts.Force, opts.IgnoreExisting)
	results = append(results, attachmentResults...)
	if copyErr == nil {
		copyErr = attachmentErr
	}
	return results, copiedID, copyErr
}

func copyAttachments(ctx context.Context, spec model.RepoSpec, toRepo repos.Repo, ref model.AttachmentContainerRef, attachments []model.Attachment, force, ignoreExisting bool) ([]OperationResult, error) {
	relDir, err := model.RelAttachmentsDir(ref)
	if err != nil {
		return nil, err
	}
	var results []OperationResult
	for _, att := range attachments {
		var bytes []byte
		var aErr error
		resName := fmt.Sprintf("%s/%s", relDir, att.Name)
		bytes, aErr = commands.AttachmentFetch(ctx, spec, ref, att.Name, false)
		if aErr != nil {
			aErr = fmt.Errorf("could not fetch attachment %s to %v: %w", att.Name, ref, aErr)
			results = append(results, OperationResult{
				Type:       opResultErr,
				ResourceId: resName,
				Text:       aErr.Error(),
			})
			if err == nil {
				err = aErr
			}
			continue
		}
		wErr := toRepo.ImportAttachment(ctx, ref, att, bytes, force)
		if wErr != nil {
			wErr = fmt.Errorf("could not import attachment %s to %v: %w", att.Name, ref, wErr)
			results = append(results, OperationResult{
				Type:       opResultErr,
				ResourceId: resName,
				Text:       wErr.Error(),
			})
			doIgnore := ignoreExisting && errors.Is(wErr, repos.ErrAttachmentExists)
			if err == nil && !doIgnore {
				err = wErr
			}
			continue
		}
		results = append(results, OperationResult{
			Type:       opResultOK,
			ResourceId: resName,
		})
	}
	return results, err
}

func copyThingModel(ctx context.Context, version model.FoundVersion, target repos.Repo, opts repos.ImportOptions) (repos.ImportResult, error) {
	spec := model.NewSpecFromFoundSource(version.FoundIn)
	_, thing, err, errs := commands.FetchByTMID(ctx, spec, version.TMID, false)
	if err == nil && len(errs) > 0 { // spec cannot be empty, therefore, there can be at most one RepoAccessError
		err = errs[0]
	}
	if err != nil {
		e := fmt.Errorf("cannot fetch %s from repo %s: %w", version.TMID, version.FoundIn, err)
		Stderrf("Error fetching %s: %v", version.TMID, err)
		return repos.ImportResultFromError(e)
	}

	res, err := commands.NewImportCommand(time.Now).ImportFile(ctx, thing, target, opts)
	return res, err
}
