package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// OpenPullRequestsRepository is the port to the open pull requests the
// auto-merge marker walks, and to the one change it makes to them. It offers
// no way to approve or to merge a pull request, on purpose: the marker only
// turns auto-merge on, and GitHub merges once the pull request's own rules
// are met.
type OpenPullRequestsRepository interface {
	// FindAllByAuthor lists the open pull requests author opened in the
	// repositories owner owns. A listing is complete or an error, never
	// partial.
	FindAllByAuthor(ctx context.Context, owner, author string) ([]entities.OpenPullRequest, error)

	// EnableAutoMerge turns on auto-merge for the pull request, to land it
	// with method (`merge`, `squash` or `rebase`) once it is ready.
	EnableAutoMerge(ctx context.Context, pullRequest entities.OpenPullRequest, method string) error
}
