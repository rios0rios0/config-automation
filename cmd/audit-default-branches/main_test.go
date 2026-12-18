package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
	doubles "github.com/rios0rios0/config-automation/test/domain/doubles/repositories"
)

// environment returns a getenv that answers from values.
func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// parseNow is the moment the parsed window ends.
func parseNow() time.Time {
	return time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC)
}

func TestParseInput(t *testing.T) {
	t.Parallel()

	withToken := environment(map[string]string{"GH_TOKEN": "fixture-token-placeholder"})

	t.Run("should build the input with the window ending now", func(t *testing.T) {
		t.Parallel()
		// given
		owner, mergers := " medhub-life ", "rios0rios0-bot, another-bot, Rios0rios0-Bot"

		// when
		input, err := parseInput(owner, 26*time.Hour, mergers, withToken, parseNow())

		// then
		require.NoError(t, err)
		assert.Equal(t, commands.AuditDefaultBranchesInput{
			Owner:  "medhub-life",
			Since:  time.Date(2026, 12, 17, 4, 0, 0, 0, time.UTC),
			Policy: entities.DefaultBranchAuditPolicy{ForbiddenMergers: []string{"rios0rios0-bot", "another-bot"}},
		}, input)
	})

	t.Run("should accept GITHUB_TOKEN when GH_TOKEN is unset", func(t *testing.T) {
		t.Parallel()
		// given
		getenv := environment(map[string]string{"GITHUB_TOKEN": "fixture-token-placeholder"})

		// when
		_, err := parseInput("rios0rios0", time.Hour, "rios0rios0-bot", getenv, parseNow())

		// then
		require.NoError(t, err)
	})

	cases := []struct {
		name    string
		owner   string
		window  time.Duration
		mergers string
		getenv  func(string) string
		want    string
	}{
		{"should refuse a missing owner", " ", time.Hour, "rios0rios0-bot", withToken, "--owner is required"},
		{
			"should refuse an owner that is not a login",
			"rios0rios0 user:x",
			time.Hour,
			"rios0rios0-bot",
			withToken,
			"not a GitHub login",
		},
		{"should refuse an empty window", "rios0rios0", 0, "rios0rios0-bot", withToken, "--window"},
		{
			"should refuse a window past a month",
			"rios0rios0",
			32 * 24 * time.Hour,
			"rios0rios0-bot",
			withToken,
			"--window",
		},
		{"should refuse an empty merger list", "rios0rios0", time.Hour, " , ", withToken, "at least one login"},
		{
			"should refuse a merger that is not a login",
			"rios0rios0",
			time.Hour,
			"bot!",
			withToken,
			"not a GitHub login",
		},
		{
			"should refuse to run without a token",
			"rios0rios0",
			time.Hour,
			"rios0rios0-bot",
			environment(nil),
			"GH_TOKEN",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// given
			owner, window, mergers := tc.owner, tc.window, tc.mergers

			// when
			_, err := parseInput(owner, window, mergers, tc.getenv, parseNow())

			// then
			require.ErrorContains(t, err, tc.want)
		})
	}
}

// auditCommand wires the command to doubles holding one private repository
// with the given activity.
func auditCommand(activity entities.DefaultBranchActivity) *commands.AuditDefaultBranchesCommand {
	reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(activity.Repository)
	activityRepo := doubles.NewInMemoryDefaultBranchActivityRepository().WithActivity(activity)
	return commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo)
}

func auditInput() commands.AuditDefaultBranchesInput {
	return commands.AuditDefaultBranchesInput{
		Owner:  "rios0rios0",
		Since:  builders.AuditWindowStart(),
		Policy: entities.DefaultBranchAuditPolicy{ForbiddenMergers: []string{"rios0rios0-bot"}},
	}
}

func TestExecute(t *testing.T) {
	t.Parallel()

	t.Run("should exit 0 and say so when nothing reached a default branch the wrong way", func(t *testing.T) {
		t.Parallel()
		// given
		command := auditCommand(builders.NewDefaultBranchActivityBuilder().
			WithCommit(builders.MergedCommit("abc1234def", 4, time.Hour)).Build())
		var report strings.Builder

		// when
		exitCode := execute(context.Background(), command, auditInput(), &report)

		// then
		assert.Equal(t, exitSuccess, exitCode)
		assert.Contains(t, report.String(), "1 private repositories audited")
		assert.Contains(t, report.String(), "No commit reached a default branch")
	})

	t.Run("should exit 1 and list each violation when one is found", func(t *testing.T) {
		t.Parallel()
		// given
		command := auditCommand(builders.NewDefaultBranchActivityBuilder().
			WithCommit(builders.PushedCommit("abc1234def", "rios0rios0-bot", time.Hour)).
			WithMergedPullRequest(builders.PullRequestMergedBy(3, "rios0rios0-bot", time.Hour)).Build())
		var report strings.Builder

		// when
		exitCode := execute(context.Background(), command, auditInput(), &report)

		// then
		assert.Equal(t, exitFailure, exitCode)
		assert.Contains(t, report.String(), "| `direct_push` | `rios0rios0/example` | [`abc1234`]")
		assert.Contains(t, report.String(), "| `merged_by_bot` | `rios0rios0/example` | [#3]")
	})

	t.Run("should exit 1 when a repository could not be read", func(t *testing.T) {
		t.Parallel()
		// given
		repository := builders.NewRepositoryBuilder().AsPrivate().Build()
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(repository)
		activityRepo := doubles.NewInMemoryDefaultBranchActivityRepository().
			WithError(repository, errors.New("Resource not accessible by personal access token"))
		command := commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo)
		var report strings.Builder

		// when
		exitCode := execute(context.Background(), command, auditInput(), &report)

		// then
		assert.Equal(t, exitFailure, exitCode)
		assert.Contains(t, report.String(), "Could not be read")
	})

	t.Run("should exit 1 when the repositories cannot be listed", func(t *testing.T) {
		t.Parallel()
		// given
		reposRepo := doubles.NewInMemoryRepositoriesRepository()
		reposRepo.ErrorOnList = errors.New("listing refused")
		command := commands.NewAuditDefaultBranchesCommand(
			reposRepo,
			doubles.NewInMemoryDefaultBranchActivityRepository(),
		)
		var report strings.Builder

		// when
		exitCode := execute(context.Background(), command, auditInput(), &report)

		// then
		assert.Equal(t, exitFailure, exitCode)
		assert.Contains(t, report.String(), "could not be listed")
	})
}

func TestMarkdownCell(t *testing.T) {
	t.Parallel()

	t.Run("should keep a headline inside one table cell", func(t *testing.T) {
		t.Parallel()
		// given
		headline := "fix: a | b\nwith `code`"

		// when
		cell := markdownCell(headline)

		// then
		assert.Equal(t, `fix: a \| b with 'code'`, cell)
	})
}
