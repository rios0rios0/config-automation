package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// CheckRunsRepository is the port for the checks a repository's CI
// reports on its pull requests: where the audit reads the CI gate that
// the `main-protection` ruleset must require.
type CheckRunsRepository interface {
	// FindAllByRecentMergedPullRequests returns, for each of the (at most)
	// `limit` pull requests most recently merged into branch, latest merge
	// first, the names of the check runs that the GitHub App appID
	// reported on its head commit: the commit whose checks let it merge.
	// A pull request on which the app reported nothing is kept, with no
	// names. Empty when no pull request was merged; an error when it
	// cannot tell.
	FindAllByRecentMergedPullRequests(
		ctx context.Context,
		owner, name, branch string,
		appID int64,
		limit int,
	) ([]entities.MergedPullRequestChecks, error)
}
