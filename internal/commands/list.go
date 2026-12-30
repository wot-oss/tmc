package commands

import (
	"context"

	"github.com/wot-oss/tmc/internal/model"
	"github.com/wot-oss/tmc/internal/repos"
)

//nolint:staticcheck // Keep access errors adjacent to the primary error for existing callers.
func List(ctx context.Context, rSpec model.RepoSpec, search *model.Filters) (model.SearchResult, error, []*repos.RepoAccessError) {
	u, err := repos.GetUnion(rSpec)
	if err != nil {
		return model.SearchResult{}, err, nil
	}
	sr, errs := u.List(ctx, search)
	return sr, nil, errs
}
