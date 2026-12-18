package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// CheckRunsRepository is the port for the checks a repository's CI
// reports on the pull requests merged into it: where the audit reads the
// CI gate that the `main-protection` ruleset must require. Two reads, so
// the audit can stop at the merges it needs (DesiredGateSampleSize).
type CheckRunsRepository interface {
	// FindAllMergedPullRequests returns the (at most) `limit` pull
	// requests most recently merged into branch, latest merge first. Empty
	// when none was merged; an error when it cannot tell.
	FindAllMergedPullRequests(
		ctx context.Context,
		owner, name, branch string,
		limit int,
	) ([]entities.MergedPullRequestHead, error)

	// FindAllByCommit returns the names of the check runs that the GitHub
	// App appID reported on the commit, the latest run of each; empty when
	// it reported none.
	FindAllByCommit(ctx context.Context, owner, name, sha string, appID int64) ([]string, error)
}
