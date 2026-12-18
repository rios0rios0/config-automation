package repositories

import (
	"context"
	"fmt"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// firstSeededPullRequest numbers the first merged pull request seeded for
// a repo; each later one, merged before it, takes the number below.
const firstSeededPullRequest = 100

// InMemoryCheckRunsRepository answers both reads from merged pull requests
// seeded per repo name, latest merge first, each with the check runs on
// its head commit. It records every call, so a test can tell which
// repositories the audit read, on which branch, how far back, for which
// app, and how many head commits it read before it stopped.
type InMemoryCheckRunsRepository struct {
	MergedByRepo   map[string][]entities.MergedPullRequestHead
	CheckRunsBySHA map[string][]string

	// Lookups holds the repo name of every listing, in call order; Branches
	// and Limits what each one named.
	Lookups  []string
	Branches []string
	Limits   []int
	// CommitLookups holds every head commit read, in call order; AppIDs
	// the app each one named.
	CommitLookups []string
	AppIDs        []int64

	ErrorOnFind   error
	ErrorOnCommit error
}

// NewInMemoryCheckRunsRepository builds the double.
func NewInMemoryCheckRunsRepository() *InMemoryCheckRunsRepository {
	return &InMemoryCheckRunsRepository{
		MergedByRepo:   map[string][]entities.MergedPullRequestHead{},
		CheckRunsBySHA: map[string][]string{},
	}
}

// WithMergedPullRequest seeds one more merged pull request of a repo,
// merged before the ones already seeded, whose head commit carries the
// given check runs.
func (r *InMemoryCheckRunsRepository) WithMergedPullRequest(
	name string,
	checkRuns ...string,
) *InMemoryCheckRunsRepository {
	number := firstSeededPullRequest - len(r.MergedByRepo[name])
	sha := fmt.Sprintf("%s-%d", name, number)
	r.MergedByRepo[name] = append(r.MergedByRepo[name], entities.MergedPullRequestHead{Number: number, HeadSHA: sha})
	r.CheckRunsBySHA[sha] = checkRuns
	return r
}

func (r *InMemoryCheckRunsRepository) FindAllMergedPullRequests(
	_ context.Context,
	_, name, branch string,
	limit int,
) ([]entities.MergedPullRequestHead, error) {
	r.Lookups = append(r.Lookups, name)
	r.Branches = append(r.Branches, branch)
	r.Limits = append(r.Limits, limit)
	if r.ErrorOnFind != nil {
		return nil, r.ErrorOnFind
	}
	merged := r.MergedByRepo[name]
	if len(merged) > limit {
		merged = merged[:limit]
	}
	return append([]entities.MergedPullRequestHead{}, merged...), nil
}

func (r *InMemoryCheckRunsRepository) FindAllByCommit(
	_ context.Context,
	_, _, sha string,
	appID int64,
) ([]string, error) {
	r.CommitLookups = append(r.CommitLookups, sha)
	r.AppIDs = append(r.AppIDs, appID)
	if r.ErrorOnCommit != nil {
		return nil, r.ErrorOnCommit
	}
	return append([]string{}, r.CheckRunsBySHA[sha]...), nil
}

// Ensure interface compliance.
var _ repositories.CheckRunsRepository = (*InMemoryCheckRunsRepository)(nil)
