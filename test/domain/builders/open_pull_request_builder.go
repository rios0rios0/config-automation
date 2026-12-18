package builders

import (
	"fmt"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// OpenPullRequestBuilder constructs entities.OpenPullRequest values for tests
// with a fluent API. The defaults are a pull request the auto-merge marker
// marks: opened by `rios0rios0-bot` into `main` of a public, non-fork
// repository of `rios0rios0` that allows auto-merge and requires the pipelines
// gate (`checks / gate`) on its default branch, never marked before.
type OpenPullRequestBuilder struct {
	pullRequest entities.OpenPullRequest
}

// NewOpenPullRequestBuilder returns a builder seeded with those defaults.
func NewOpenPullRequestBuilder() *OpenPullRequestBuilder {
	repository := NewRepositoryBuilder().WithCompliantSettings().Build()
	return &OpenPullRequestBuilder{
		pullRequest: entities.OpenPullRequest{
			ID:                          "PR_example1",
			Number:                      1,
			URL:                         "https://github.com/rios0rios0/example/pull/1",
			Author:                      "rios0rios0-bot",
			BaseBranch:                  repository.DefaultBranch,
			DefaultBranchRequiredChecks: []string{"checks / gate"},
			Repository:                  repository,
		},
	}
}

// WithNumber sets the number, and the ID and URL that follow from it.
func (b *OpenPullRequestBuilder) WithNumber(number int) *OpenPullRequestBuilder {
	b.pullRequest.Number = number
	b.pullRequest.ID = fmt.Sprintf("PR_example%d", number)
	b.pullRequest.URL = fmt.Sprintf("https://github.com/%s/pull/%d", b.pullRequest.Repository.QualifiedName(), number)
	return b
}

// WithID overrides the GraphQL node ID.
func (b *OpenPullRequestBuilder) WithID(id string) *OpenPullRequestBuilder {
	b.pullRequest.ID = id
	return b
}

// WithAuthor sets the login that opened the pull request.
func (b *OpenPullRequestBuilder) WithAuthor(author string) *OpenPullRequestBuilder {
	b.pullRequest.Author = author
	return b
}

// WithRepository sets the repository the pull request targets.
func (b *OpenPullRequestBuilder) WithRepository(repository entities.Repository) *OpenPullRequestBuilder {
	b.pullRequest.Repository = repository
	return b
}

// WithBaseBranch sets the branch the pull request merges into.
func (b *OpenPullRequestBuilder) WithBaseBranch(branch string) *OpenPullRequestBuilder {
	b.pullRequest.BaseBranch = branch
	return b
}

// WithDefaultBranchRequiredChecks sets the required status check contexts of
// the repository's default branch; none means the branch requires no check.
func (b *OpenPullRequestBuilder) WithDefaultBranchRequiredChecks(contexts ...string) *OpenPullRequestBuilder {
	b.pullRequest.DefaultBranchRequiredChecks = contexts
	return b
}

// AsDraft marks the pull request as a draft.
func (b *OpenPullRequestBuilder) AsDraft() *OpenPullRequestBuilder {
	b.pullRequest.Draft = true
	return b
}

// WithAutoMergeEnabled has auto-merge on, which also means it was toggled.
func (b *OpenPullRequestBuilder) WithAutoMergeEnabled() *OpenPullRequestBuilder {
	b.pullRequest.AutoMergeEnabled = true
	b.pullRequest.AutoMergeToggled = true
	return b
}

// WithAutoMergeToggledOff has auto-merge off after someone had it on, or
// turned it off: the timeline records the toggle, nothing is enabled now.
func (b *OpenPullRequestBuilder) WithAutoMergeToggledOff() *OpenPullRequestBuilder {
	b.pullRequest.AutoMergeEnabled = false
	b.pullRequest.AutoMergeToggled = true
	return b
}

// Build returns the pull request.
func (b *OpenPullRequestBuilder) Build() entities.OpenPullRequest {
	return b.pullRequest
}
