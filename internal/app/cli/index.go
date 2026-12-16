package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/wot-oss/tmc/internal/model"
	"github.com/wot-oss/tmc/internal/repos"
)

func Index(ctx context.Context, spec model.RepoSpec) error {
	var rs []repos.Repo
	if spec.IsEmpty() {
		var err error
		rs, err = repos.All()
		if err != nil {
			Stderrf("could not initialize repositories: %v", err)
			return err
		}
		if len(rs) == 0 {
			err := errors.New("no enabled repositories configured")
			Stderrf("%v", err)
			return err
		}
	} else {
		repo, err := repos.Get(spec)
		if err != nil {
			Stderrf("could not initialize a repo instance for %v: %v. check config", spec, err)
			return err
		}
		rs = append(rs, repo)
	}

	var summary []string
	var errs []error
	for _, repo := range rs {
		name := repo.Spec().String()
		switch repo.(type) {
		case *repos.HttpRepo:
			summary = append(summary, fmt.Sprintf("  %s: skipped (read-only)", name))
		case *repos.TmcRepo:
			summary = append(summary, fmt.Sprintf("  %s: skipped (index managed remotely)", name))
		default:
			_, _, _, _, err := repo.Index(ctx)
			if err != nil {
				summary = append(summary, fmt.Sprintf("  %s: failed (%v)", name, err))
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
				continue
			}
			summary = append(summary, fmt.Sprintf("  %s: updated", name))
		}
	}

	fmt.Println("Index completed:")
	for _, line := range summary {
		fmt.Println(line)
	}
	if err := errors.Join(errs...); err != nil {
		Stderrf("could not update indexes: %v", err)
		return err
	}
	return nil
}
