package commands_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
	doubles "github.com/rios0rios0/config-automation/test/domain/doubles/repositories"
)

// markAutoMergeRun is what a run reported through its listeners.
type markAutoMergeRun struct {
	marked   []string
	applied  []bool
	skipped  map[string]string
	failed   map[string]error
	summary  *commands.MarkAutoMergeSummary
	runError error
}

// executeMarkAutoMerge runs the command against repository and collects
// everything its listeners report.
func executeMarkAutoMerge(
	repository *doubles.InMemoryOpenPullRequestsRepository,
	input commands.MarkAutoMergeInput,
) markAutoMergeRun {
	run := markAutoMergeRun{skipped: map[string]string{}, failed: map[string]error{}}
	command := commands.NewMarkAutoMergeCommand(repository)
	command.Execute(context.TODO(), input, commands.MarkAutoMergeListeners{
		OnMark: func(pullRequest entities.OpenPullRequest, applied bool) {
			run.marked = append(run.marked, pullRequest.Reference())
			run.applied = append(run.applied, applied)
		},
		OnSkip: func(pullRequest entities.OpenPullRequest, reason string) {
			run.skipped[pullRequest.Reference()] = reason
		},
		OnFailure: func(pullRequest entities.OpenPullRequest, err error) {
			run.failed[pullRequest.Reference()] = err
		},
		OnSuccess: func(summary commands.MarkAutoMergeSummary) { run.summary = &summary },
		OnError:   func(err error) { run.runError = err },
	})
	return run
}

// markInput is the input of a run over rios0rios0's repositories for both of
// the accounts the marker serves.
func markInput(dryRun bool) commands.MarkAutoMergeInput {
	return commands.MarkAutoMergeInput{
		Owner:   "rios0rios0",
		Authors: []string{"rios0rios0", "rios0rios0-bot"},
		DryRun:  dryRun,
	}
}

func TestMarkAutoMergeCommand(t *testing.T) {
	t.Parallel()

	t.Run("should call OnMark for the bot's pull request and OnSkip for the owner's own", func(t *testing.T) {
		t.Parallel()
		// given: even with the owner on the author list, its own pull request
		// is never marked, because the owner is the account that approves.
		botPullRequest := builders.NewOpenPullRequestBuilder().WithNumber(7).Build()
		ownPullRequest := builders.NewOpenPullRequestBuilder().WithNumber(3).WithAuthor("rios0rios0").Build()
		repository := doubles.NewInMemoryOpenPullRequestsRepository().
			WithOpen("rios0rios0-bot", botPullRequest).
			WithOpen("rios0rios0", ownPullRequest)

		// when
		run := executeMarkAutoMerge(repository, markInput(false))

		// then
		require.NoError(t, run.runError)
		assert.Equal(t, []string{"rios0rios0/example#7"}, run.marked)
		assert.Equal(t, []bool{true}, run.applied)
		assert.Equal(t, []doubles.EnabledAutoMerge{
			{PullRequestID: botPullRequest.ID, Method: entities.AutoMergeMethod},
		}, repository.Enabled)
		assert.Equal(t, map[string]string{"rios0rios0/example#3": entities.AutoMergeSkipOwnersOwn}, run.skipped)
		assert.Equal(t, &commands.MarkAutoMergeSummary{Marked: 1, Skipped: 1}, run.summary)
	})

	t.Run("should call OnMark without marking anything when the run is dry", func(t *testing.T) {
		t.Parallel()
		// given
		repository := doubles.NewInMemoryOpenPullRequestsRepository().
			WithOpen("rios0rios0-bot", builders.NewOpenPullRequestBuilder().WithNumber(7).Build())

		// when
		run := executeMarkAutoMerge(repository, markInput(true))

		// then
		require.NoError(t, run.runError)
		assert.Equal(t, []string{"rios0rios0/example#7"}, run.marked)
		assert.Equal(t, []bool{false}, run.applied)
		assert.Empty(t, repository.Enabled)
		assert.Equal(t, &commands.MarkAutoMergeSummary{Marked: 1}, run.summary)
	})

	t.Run("should call OnSkip and count it apart when auto-merge is already on", func(t *testing.T) {
		t.Parallel()
		// given
		repository := doubles.NewInMemoryOpenPullRequestsRepository().
			WithOpen("rios0rios0-bot", builders.NewOpenPullRequestBuilder().WithNumber(7).WithAutoMergeEnabled().Build())

		// when
		run := executeMarkAutoMerge(repository, markInput(false))

		// then
		assert.Empty(t, repository.Enabled)
		assert.Equal(t, map[string]string{"rios0rios0/example#7": entities.AutoMergeSkipAlreadyEnabled}, run.skipped)
		assert.Equal(t, &commands.MarkAutoMergeSummary{Already: 1}, run.summary)
	})

	t.Run("should call OnSkip and never undo it when someone turned auto-merge off", func(t *testing.T) {
		t.Parallel()
		// given
		repository := doubles.NewInMemoryOpenPullRequestsRepository().
			WithOpen("rios0rios0-bot", builders.NewOpenPullRequestBuilder().
				WithNumber(9).WithAutoMergeToggledOff().Build())

		// when
		run := executeMarkAutoMerge(repository, markInput(false))

		// then
		assert.Empty(t, repository.Enabled)
		assert.Equal(t, map[string]string{"rios0rios0/example#9": entities.AutoMergeSkipToggledBefore}, run.skipped)
		assert.Equal(t, &commands.MarkAutoMergeSummary{Skipped: 1}, run.summary)
	})

	t.Run("should call OnSkip for a pull request in a private repository", func(t *testing.T) {
		t.Parallel()
		// given
		private := builders.NewRepositoryBuilder().WithName("cv").AsPrivate().WithCompliantSettings().Build()
		repository := doubles.NewInMemoryOpenPullRequestsRepository().
			WithOpen("rios0rios0", builders.NewOpenPullRequestBuilder().WithRepository(private).WithNumber(2).Build())

		// when
		run := executeMarkAutoMerge(repository, markInput(false))

		// then
		assert.Empty(t, repository.Enabled)
		assert.Equal(t, map[string]string{"rios0rios0/cv#2": entities.AutoMergeSkipPrivate}, run.skipped)
		assert.Equal(t, &commands.MarkAutoMergeSummary{Skipped: 1}, run.summary)
	})

	t.Run("should call OnFailure and go on when GitHub refuses to mark a pull request", func(t *testing.T) {
		t.Parallel()
		// given
		refused := builders.NewOpenPullRequestBuilder().WithNumber(4).Build()
		accepted := builders.NewOpenPullRequestBuilder().WithNumber(5).Build()
		repository := doubles.NewInMemoryOpenPullRequestsRepository().WithOpen("rios0rios0-bot", refused, accepted)
		refusal := errors.New("graphql refused the request: Pull request is in clean status")
		repository.ErrorOnEnable[refused.ID] = refusal

		// when
		run := executeMarkAutoMerge(repository, markInput(false))

		// then
		require.NoError(t, run.runError)
		assert.Equal(t, map[string]error{"rios0rios0/example#4": refusal}, run.failed)
		assert.Equal(t, []string{accepted.ID}, repository.EnabledIDs())
		assert.Equal(t, &commands.MarkAutoMergeSummary{Marked: 1, Failed: 1}, run.summary)
	})

	t.Run("should call OnError and mark nothing when a listing fails", func(t *testing.T) {
		t.Parallel()
		// given
		repository := doubles.NewInMemoryOpenPullRequestsRepository().
			WithOpen("rios0rios0", builders.NewOpenPullRequestBuilder().WithNumber(1).WithAuthor("rios0rios0").Build())
		listingFailure := errors.New("502 Bad Gateway")
		repository.ErrorOnFind["rios0rios0-bot"] = listingFailure

		// when
		run := executeMarkAutoMerge(repository, markInput(false))

		// then
		require.ErrorIs(t, run.runError, listingFailure)
		assert.Contains(t, run.runError.Error(), "rios0rios0-bot")
		assert.Empty(t, repository.Enabled)
		assert.Nil(t, run.summary)
	})

	t.Run("should mark a pull request once when two listings return it", func(t *testing.T) {
		t.Parallel()
		// given
		pullRequest := builders.NewOpenPullRequestBuilder().WithNumber(8).Build()
		repository := doubles.NewInMemoryOpenPullRequestsRepository().
			WithOpen("rios0rios0", pullRequest).
			WithOpen("rios0rios0-bot", pullRequest)

		// when
		run := executeMarkAutoMerge(repository, markInput(false))

		// then
		assert.Equal(t, []string{pullRequest.ID}, repository.EnabledIDs())
		assert.Equal(t, &commands.MarkAutoMergeSummary{Marked: 1}, run.summary)
	})

	t.Run("should call OnError without listing anything when no author is given", func(t *testing.T) {
		t.Parallel()
		// given
		repository := doubles.NewInMemoryOpenPullRequestsRepository()
		input := commands.MarkAutoMergeInput{Owner: "rios0rios0"}

		// when
		run := executeMarkAutoMerge(repository, input)

		// then
		require.Error(t, run.runError)
		assert.Empty(t, repository.Lookups)
		assert.Nil(t, run.summary)
	})
}
