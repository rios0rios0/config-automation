package entities_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

func TestOpenPullRequestAutoMergeSkipReason(t *testing.T) {
	t.Parallel()

	owner := "rios0rios0"
	allowingAutoMerge := entities.DesiredRepoSettings()
	refusingAutoMerge := entities.DesiredRepoSettings()
	refusingAutoMerge.AllowAutoMerge = false

	cases := []struct {
		name        string
		pullRequest entities.OpenPullRequest
		want        string
	}{
		{
			name:        "should mark a pull request into the default branch of a public repository of the owner",
			pullRequest: builders.NewOpenPullRequestBuilder().Build(),
			want:        "",
		},
		{
			name: "should match the owner whatever its case",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().WithOwner("Rios0rios0").WithSettings(allowingAutoMerge).Build(),
			).Build(),
			want: "",
		},
		{
			name: "should skip a pull request in a repository another owner holds",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().WithOwner("medhub-life").WithSettings(allowingAutoMerge).Build(),
			).Build(),
			want: entities.AutoMergeSkipOtherOwner,
		},
		{
			name: "should skip a pull request in a private repository",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().AsPrivate().WithSettings(allowingAutoMerge).Build(),
			).Build(),
			want: entities.AutoMergeSkipPrivate,
		},
		{
			name: "should skip a pull request in a fork",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().AsFork().WithSettings(allowingAutoMerge).Build(),
			).Build(),
			want: entities.AutoMergeSkipFork,
		},
		{
			name: "should skip a pull request in an archived repository",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().AsArchived().WithSettings(allowingAutoMerge).Build(),
			).Build(),
			want: entities.AutoMergeSkipArchived,
		},
		{
			name: "should skip a pull request in a repository that does not allow auto-merge",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().WithSettings(refusingAutoMerge).Build(),
			).Build(),
			want: entities.AutoMergeSkipNotAllowed,
		},
		{
			name:        "should skip a repository whose default branch requires no status check",
			pullRequest: builders.NewOpenPullRequestBuilder().WithDefaultBranchRequiredChecks().Build(),
			want:        entities.AutoMergeSkipGateNotRequired,
		},
		{
			name: "should skip a repository whose required status checks hold no gate",
			pullRequest: builders.NewOpenPullRequestBuilder().WithDefaultBranchRequiredChecks(
				"default / go / tests > test:all",
				"dependency-updates / security > verify:dependency-updates",
			).Build(),
			want: entities.AutoMergeSkipGateNotRequired,
		},
		{
			name:        "should mark a pull request when the default branch requires `checks / gate`",
			pullRequest: builders.NewOpenPullRequestBuilder().WithDefaultBranchRequiredChecks("checks / gate").Build(),
			want:        "",
		},
		{
			name: "should mark a pull request when the default branch requires `default / go / gate` among other checks",
			pullRequest: builders.NewOpenPullRequestBuilder().WithDefaultBranchRequiredChecks(
				"dependency-updates / security > verify:dependency-updates",
				"default / go / gate",
			).Build(),
			want: "",
		},
		{
			name: "should not take a check that merely contains the word gate for the gate",
			pullRequest: builders.NewOpenPullRequestBuilder().WithDefaultBranchRequiredChecks(
				"security > gate:policy", "checks / gates", "gatekeeper",
			).Build(),
			want: entities.AutoMergeSkipGateNotRequired,
		},
		{
			name: "should report a missing gate before the pull request's own reasons",
			pullRequest: builders.NewOpenPullRequestBuilder().WithDefaultBranchRequiredChecks().
				AsDraft().Build(),
			want: entities.AutoMergeSkipGateNotRequired,
		},
		{
			name: "should report the repository's visibility before a missing gate",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().AsPrivate().WithSettings(allowingAutoMerge).Build(),
			).WithDefaultBranchRequiredChecks().Build(),
			want: entities.AutoMergeSkipPrivate,
		},
		{
			name:        "should never mark a pull request the owner opened, since the owner approves pull requests",
			pullRequest: builders.NewOpenPullRequestBuilder().WithAuthor("Rios0rios0").Build(),
			want:        entities.AutoMergeSkipOwnersOwn,
		},
		{
			name:        "should skip a pull request into a branch other than the default one",
			pullRequest: builders.NewOpenPullRequestBuilder().WithBaseBranch("feat/first-of-a-chain").Build(),
			want:        entities.AutoMergeSkipNotDefaultBranch,
		},
		{
			name: "should follow a default branch that is not called main",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().WithDefaultBranch("master").WithSettings(allowingAutoMerge).Build(),
			).WithBaseBranch("master").Build(),
			want: "",
		},
		{
			name:        "should skip a draft",
			pullRequest: builders.NewOpenPullRequestBuilder().AsDraft().Build(),
			want:        entities.AutoMergeSkipDraft,
		},
		{
			name:        "should report a pull request whose auto-merge is already on",
			pullRequest: builders.NewOpenPullRequestBuilder().WithAutoMergeEnabled().Build(),
			want:        entities.AutoMergeSkipAlreadyEnabled,
		},
		{
			name:        "should never turn auto-merge back on once someone turned it off",
			pullRequest: builders.NewOpenPullRequestBuilder().WithAutoMergeToggledOff().Build(),
			want:        entities.AutoMergeSkipToggledBefore,
		},
		{
			name: "should report the repository's reason before the pull request's own",
			pullRequest: builders.NewOpenPullRequestBuilder().WithRepository(
				builders.NewRepositoryBuilder().AsPrivate().WithSettings(allowingAutoMerge).Build(),
			).AsDraft().Build(),
			want: entities.AutoMergeSkipPrivate,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// given
			pullRequest := tc.pullRequest

			// when
			reason := pullRequest.AutoMergeSkipReason(owner)

			// then
			assert.Equal(t, tc.want, reason)
		})
	}
}

func TestIsGateCheck(t *testing.T) {
	t.Parallel()

	cases := []struct {
		context string
		want    bool
	}{
		{context: "gate", want: true},
		{context: "checks / gate", want: true},
		{context: "default / go / gate", want: true},
		{context: "default / gate", want: true},
		{context: "checks / gates", want: false},
		{context: "checks /gate", want: false},
		{context: "security > gate:policy", want: false},
		{context: "gatekeeper", want: false},
		{context: "", want: false},
	}

	for _, tc := range cases {
		t.Run(fmt.Sprintf("should judge %q", tc.context), func(t *testing.T) {
			t.Parallel()
			// given
			context := tc.context

			// when
			isGate := entities.IsGateCheck(context)

			// then
			assert.Equal(t, tc.want, isGate)
		})
	}
}

func TestOpenPullRequestReference(t *testing.T) {
	t.Parallel()

	t.Run("should name the pull request by its qualified repository and number", func(t *testing.T) {
		t.Parallel()
		// given
		pullRequest := builders.NewOpenPullRequestBuilder().WithNumber(42).Build()

		// when
		reference := pullRequest.Reference()

		// then
		assert.Equal(t, "rios0rios0/example#42", reference)
	})
}
