package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/wot-oss/tmc/internal/model"
	"github.com/wot-oss/tmc/internal/repos"
	"github.com/wot-oss/tmc/internal/repos/mocks"
	"github.com/wot-oss/tmc/internal/testutils"
	rMocks "github.com/wot-oss/tmc/internal/testutils/reposmocks"
)

func TestIndex(t *testing.T) {
	t.Run("no repo", func(t *testing.T) {
		rMocks.MockReposGet(t, rMocks.CreateMockGetFunction(t, model.NewRepoSpec("repoName"), nil, repos.ErrRepoNotFound))

		err := Index(context.Background(), model.NewRepoSpec("repoName"))
		assert.Error(t, err)
	})

	t.Run("error building index", func(t *testing.T) {
		r := mocks.NewRepo(t)
		rMocks.MockReposGet(t, rMocks.CreateMockGetFunction(t, model.NewDirSpec("somewhere"), r, nil))

		r.On("Spec").Return(model.NewDirSpec("somewhere"))
		r.On("Index", mock.Anything).Return([]string{}, []string{}, []string{}, []string{}, errors.New("something failed")).Once()
		err := Index(context.Background(), model.NewDirSpec("somewhere"))
		assert.ErrorContains(t, err, "something failed")
	})

	t.Run("ok", func(t *testing.T) {
		r := mocks.NewRepo(t)
		rMocks.MockReposGet(t, rMocks.CreateMockGetFunction(t, model.NewDirSpec("somewhere"), r, nil))
		r.On("Spec").Return(model.NewDirSpec("somewhere"))
		r.On("Index", mock.Anything).Return([]string{}, []string{}, []string{}, []string{}, nil).Once()
		err := Index(context.Background(), model.NewDirSpec("somewhere"))
		assert.NoError(t, err)
	})
}

func TestIndexAllRepositories(t *testing.T) {
	first := mocks.NewRepo(t)
	first.On("Spec").Return(model.NewRepoSpec("first"))
	first.On("Index", mock.Anything).Return([]string{}, []string{}, []string{}, []string{}, nil).Once()
	second := mocks.NewRepo(t)
	second.On("Spec").Return(model.NewRepoSpec("second"))
	second.On("Index", mock.Anything).Return([]string{}, []string{}, []string{}, []string{}, nil).Once()

	httpRepo, err := repos.NewHttpRepo(map[string]any{repos.KeyRepoLoc: "https://example.org"}, model.NewRepoSpec("readonly"))
	require.NoError(t, err)
	tmcRepo, err := repos.NewTmcRepo(map[string]any{repos.KeyRepoLoc: "https://example.org"}, model.NewRepoSpec("remote"))
	require.NoError(t, err)
	rMocks.MockReposAll(t, rMocks.CreateMockAllFunction(nil, second, httpRepo, tmcRepo, first))

	restore, _ := testutils.ReplaceStdout()
	defer restore()
	err = Index(context.Background(), model.EmptySpec)
	assert.NoError(t, err)
}

func TestIndexContinuesAfterFailure(t *testing.T) {
	failed := mocks.NewRepo(t)
	failed.On("Spec").Return(model.NewRepoSpec("first"))
	indexErr := errors.New("index failure")
	failed.On("Index", mock.Anything).Return([]string{}, []string{}, []string{}, []string{}, indexErr).Once()
	succeeded := mocks.NewRepo(t)
	succeeded.On("Spec").Return(model.NewRepoSpec("second"))
	succeeded.On("Index", mock.Anything).Return([]string{}, []string{}, []string{}, []string{}, nil).Once()
	rMocks.MockReposAll(t, rMocks.CreateMockAllFunction(nil, failed, succeeded))

	restore, output := testutils.ReplaceStdout()
	defer restore()
	err := Index(context.Background(), model.EmptySpec)
	assert.ErrorIs(t, err, indexErr)
	summary := output()
	assert.Contains(t, summary, "named repo <first>: failed (index failure)")
	assert.Contains(t, summary, "named repo <second>: updated")
}

func TestIndexReadOnlySelection(t *testing.T) {
	spec := model.NewRepoSpec("readonly")
	repo, err := repos.NewHttpRepo(map[string]any{repos.KeyRepoLoc: "https://example.org"}, spec)
	require.NoError(t, err)
	rMocks.MockReposGet(t, rMocks.CreateMockGetFunction(t, spec, repo, nil))

	restore, output := testutils.ReplaceStdout()
	defer restore()
	assert.NoError(t, Index(context.Background(), spec))
	assert.Contains(t, output(), "named repo <readonly>: skipped (read-only)")
}

func TestIndexNoEnabledRepositories(t *testing.T) {
	rMocks.MockReposAll(t, rMocks.CreateMockAllFunction(nil))
	assert.ErrorContains(t, Index(context.Background(), model.EmptySpec), "no enabled repositories")
}

func TestIndexRepositoryInitializationFailure(t *testing.T) {
	configErr := errors.New("invalid repository")
	rMocks.MockReposAll(t, rMocks.CreateMockAllFunction(configErr))
	assert.ErrorIs(t, Index(context.Background(), model.EmptySpec), configErr)
}

func TestIndexConfiguredFileRepositories(t *testing.T) {
	first, second, disabled := t.TempDir(), t.TempDir(), t.TempDir()
	previous := viper.Get(repos.KeyRepos)
	t.Cleanup(func() { viper.Set(repos.KeyRepos, previous) })
	viper.Set(repos.KeyRepos, map[string]any{
		"first":    map[string]any{repos.KeyRepoType: repos.RepoTypeFile, repos.KeyRepoLoc: first},
		"second":   map[string]any{repos.KeyRepoType: repos.RepoTypeFile, repos.KeyRepoLoc: second},
		"disabled": map[string]any{repos.KeyRepoType: repos.RepoTypeFile, repos.KeyRepoLoc: disabled, repos.KeyRepoEnabled: false},
		"readonly": map[string]any{repos.KeyRepoType: repos.RepoTypeHttp, repos.KeyRepoLoc: "https://example.org"},
	})
	indexPath := func(dir string) string { return filepath.Join(dir, repos.RepoConfDir, repos.IndexFilename) }

	restore, output := testutils.ReplaceStdout()
	defer restore()
	require.NoError(t, Index(context.Background(), model.NewRepoSpec("first")))
	assert.FileExists(t, indexPath(first))
	_, err := os.Stat(indexPath(second))
	assert.True(t, os.IsNotExist(err))

	require.NoError(t, Index(context.Background(), model.EmptySpec))
	assert.FileExists(t, indexPath(second))
	_, err = os.Stat(indexPath(disabled))
	assert.True(t, os.IsNotExist(err))
	summary := output()
	assert.Contains(t, summary, "named repo <readonly>: skipped (read-only)")
	assert.NotContains(t, summary, "named repo <disabled>")
}
