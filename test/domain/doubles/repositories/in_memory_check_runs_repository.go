package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// InMemoryCheckRunsRepository answers FindAllByRecentMergedPullRequests
// with merged pull requests seeded per repo name, latest merge first,
// and records each lookup so a test can tell which repositories the audit
// read, on which branch, for which app, and how many pull requests it
// asked for.
type InMemoryCheckRunsRepository struct {
	PullRequestsByRepo map[string][]entities.MergedPullRequestChecks

	// Lookups holds the repo name of every call, in call order; Branches,
	// AppIDs and Limits what each one named.
	Lookups  []string
	Branches []string
	AppIDs   []int64
	Limits   []int

	ErrorOnFind error
}

// NewInMemoryCheckRunsRepository builds the double.
func NewInMemoryCheckRunsRepository() *InMemoryCheckRunsRepository {
	return &InMemoryCheckRunsRepository{PullRequestsByRepo: map[string][]entities.MergedPullRequestChecks{}}
}

// firstSeededPullRequest numbers the first merged pull request seeded for
// a repo; each later one, merged before it, takes the number below.
const firstSeededPullRequest = 100

// WithMergedPullRequest seeds one more merged pull request of a repo,
// merged before the ones already seeded, carrying the given check runs.
func (r *InMemoryCheckRunsRepository) WithMergedPullRequest(
	name string,
	checkRuns ...string,
) *InMemoryCheckRunsRepository {
	number := firstSeededPullRequest - len(r.PullRequestsByRepo[name])
	r.PullRequestsByRepo[name] = append(r.PullRequestsByRepo[name], entities.MergedPullRequestChecks{
		Number:    number,
		CheckRuns: checkRuns,
	})
	return r
}

func (r *InMemoryCheckRunsRepository) FindAllByRecentMergedPullRequests(
	_ context.Context,
	_, name, branch string,
	appID int64,
	limit int,
) ([]entities.MergedPullRequestChecks, error) {
	r.Lookups = append(r.Lookups, name)
	r.Branches = append(r.Branches, branch)
	r.AppIDs = append(r.AppIDs, appID)
	r.Limits = append(r.Limits, limit)
	if r.ErrorOnFind != nil {
		return nil, r.ErrorOnFind
	}
	pullRequests := r.PullRequestsByRepo[name]
	if len(pullRequests) > limit {
		pullRequests = pullRequests[:limit]
	}
	return append([]entities.MergedPullRequestChecks{}, pullRequests...), nil
}

// Ensure interface compliance.
var _ repositories.CheckRunsRepository = (*InMemoryCheckRunsRepository)(nil)
