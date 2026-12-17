package repositories

import (
	"context"
	"slices"
	"sync"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// EnabledAutoMerge records one EnableAutoMerge call.
type EnabledAutoMerge struct {
	PullRequestID string
	Method        string
}

// InMemoryOpenPullRequestsRepository is the in-memory double for
// repositories.OpenPullRequestsRepository. It answers each author's listing
// with the pull requests registered for that author and records every pull
// request it is asked to mark.
type InMemoryOpenPullRequestsRepository struct {
	mutex    sync.Mutex
	byAuthor map[string][]entities.OpenPullRequest
	// Enabled holds every EnableAutoMerge call that succeeded, in order.
	Enabled []EnabledAutoMerge
	// Lookups holds the author of every listing, in order.
	Lookups []string

	// ErrorOnFind maps an author to the error its listing returns, and
	// ErrorOnEnable a pull request ID to the error marking it returns.
	ErrorOnFind   map[string]error
	ErrorOnEnable map[string]error
}

// Ensure the port is satisfied at compile time.
var _ repositories.OpenPullRequestsRepository = (*InMemoryOpenPullRequestsRepository)(nil)

// NewInMemoryOpenPullRequestsRepository builds a double with no pull request.
func NewInMemoryOpenPullRequestsRepository() *InMemoryOpenPullRequestsRepository {
	return &InMemoryOpenPullRequestsRepository{
		byAuthor:      map[string][]entities.OpenPullRequest{},
		ErrorOnFind:   map[string]error{},
		ErrorOnEnable: map[string]error{},
	}
}

// WithOpen registers pull requests opened by author.
func (r *InMemoryOpenPullRequestsRepository) WithOpen(
	author string,
	pullRequests ...entities.OpenPullRequest,
) *InMemoryOpenPullRequestsRepository {
	r.byAuthor[author] = append(r.byAuthor[author], pullRequests...)
	return r
}

// FindAllByAuthor returns the pull requests registered for author, or the
// error registered for it.
func (r *InMemoryOpenPullRequestsRepository) FindAllByAuthor(
	_ context.Context,
	_, author string,
) ([]entities.OpenPullRequest, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.Lookups = append(r.Lookups, author)
	if err := r.ErrorOnFind[author]; err != nil {
		return nil, err
	}
	return slices.Clone(r.byAuthor[author]), nil
}

// EnableAutoMerge records the call, or returns the error registered for the
// pull request.
func (r *InMemoryOpenPullRequestsRepository) EnableAutoMerge(
	_ context.Context,
	pullRequest entities.OpenPullRequest,
	method string,
) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if err := r.ErrorOnEnable[pullRequest.ID]; err != nil {
		return err
	}
	r.Enabled = append(r.Enabled, EnabledAutoMerge{PullRequestID: pullRequest.ID, Method: method})
	return nil
}

// EnabledIDs returns the IDs of the pull requests marked so far, in order.
func (r *InMemoryOpenPullRequestsRepository) EnabledIDs() []string {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	ids := make([]string, 0, len(r.Enabled))
	for _, enabled := range r.Enabled {
		ids = append(ids, enabled.PullRequestID)
	}
	return ids
}
