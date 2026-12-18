package builders

import (
	"fmt"
	"time"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// AuditWindowStart is the moment the builders' audit window starts.
func AuditWindowStart() time.Time {
	return time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
}

// DefaultBranchActivityBuilder constructs entities.DefaultBranchActivity
// values for tests. The default is a private repository's `main`, read since
// AuditWindowStart(), with nothing on it.
type DefaultBranchActivityBuilder struct {
	activity entities.DefaultBranchActivity
}

// NewDefaultBranchActivityBuilder returns a builder seeded with that default.
func NewDefaultBranchActivityBuilder() *DefaultBranchActivityBuilder {
	return &DefaultBranchActivityBuilder{activity: entities.DefaultBranchActivity{
		Repository: NewRepositoryBuilder().AsPrivate().Build(),
		Branch:     "main",
		Since:      AuditWindowStart(),
	}}
}

// WithRepository sets the repository the activity belongs to.
func (b *DefaultBranchActivityBuilder) WithRepository(repository entities.Repository) *DefaultBranchActivityBuilder {
	b.activity.Repository = repository
	return b
}

// WithCommit adds a commit to the default branch.
func (b *DefaultBranchActivityBuilder) WithCommit(commit entities.DefaultBranchCommit) *DefaultBranchActivityBuilder {
	b.activity.Commits = append(b.activity.Commits, commit)
	return b
}

// WithMergedPullRequest adds a pull request merged into the default branch.
func (b *DefaultBranchActivityBuilder) WithMergedPullRequest(
	pullRequest entities.MergedPullRequest,
) *DefaultBranchActivityBuilder {
	b.activity.MergedPullRequests = append(b.activity.MergedPullRequests, pullRequest)
	return b
}

// AsEmpty marks the repository as one without a default branch.
func (b *DefaultBranchActivityBuilder) AsEmpty() *DefaultBranchActivityBuilder {
	b.activity.Empty = true
	b.activity.Branch = ""
	return b
}

// Build returns the activity.
func (b *DefaultBranchActivityBuilder) Build() entities.DefaultBranchActivity {
	return b.activity
}

// PushedCommit is a commit committed `after` the window's start that no pull
// request introduced: a direct push by `login`.
func PushedCommit(sha, login string, after time.Duration) entities.DefaultBranchCommit {
	return entities.DefaultBranchCommit{
		SHA:         sha,
		URL:         fmt.Sprintf("https://github.com/rios0rios0/example/commit/%s", sha),
		Headline:    "chore: pushed straight to the default branch",
		Author:      login,
		Committer:   login,
		CommittedAt: AuditWindowStart().Add(after),
	}
}

// MergedCommit is a commit committed `after` the window's start that the pull
// request `number` introduced.
func MergedCommit(sha string, number int, after time.Duration) entities.DefaultBranchCommit {
	commit := PushedCommit(sha, "rios0rios0", after)
	commit.Headline = fmt.Sprintf("Merge pull request #%d", number)
	commit.PullRequests = []int{number}
	return commit
}

// PullRequestMergedBy is the pull request `number`, opened by
// `rios0rios0-bot` and merged by `merger` at `after` past the window's start.
func PullRequestMergedBy(number int, merger string, after time.Duration) entities.MergedPullRequest {
	return entities.MergedPullRequest{
		Number:   number,
		URL:      fmt.Sprintf("https://github.com/rios0rios0/example/pull/%d", number),
		Author:   "rios0rios0-bot",
		MergedBy: merger,
		MergedAt: AuditWindowStart().Add(after),
	}
}
