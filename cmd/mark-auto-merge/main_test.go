package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
)

// environment returns a getenv that answers from values.
func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestParseInput(t *testing.T) {
	t.Parallel()

	withToken := environment(map[string]string{"GH_TOKEN": "fixture-token-placeholder"})

	t.Run("should build the input when the owner, the authors and a token are given", func(t *testing.T) {
		t.Parallel()
		// given
		owner, authors := " rios0rios0 ", "rios0rios0-bot, renovate-like-bot"

		// when
		input, err := parseInput(owner, authors, true, withToken)

		// then
		require.NoError(t, err)
		assert.Equal(t, commands.MarkAutoMergeInput{
			Owner:   "rios0rios0",
			Authors: []string{"rios0rios0-bot", "renovate-like-bot"},
			DryRun:  true,
		}, input)
	})

	t.Run("should refuse an author list that names the owner, the account that approves", func(t *testing.T) {
		t.Parallel()
		// given
		owner, authors := "rios0rios0", "rios0rios0-bot, Rios0rios0"

		// when
		_, err := parseInput(owner, authors, false, withToken)

		// then
		require.ErrorContains(t, err, "must not name the owner")
	})

	t.Run("should accept GITHUB_TOKEN when GH_TOKEN is unset", func(t *testing.T) {
		t.Parallel()
		// given
		getenv := environment(map[string]string{"GITHUB_TOKEN": "fixture-token-placeholder"})

		// when
		_, err := parseInput("rios0rios0", "rios0rios0-bot", false, getenv)

		// then
		require.NoError(t, err)
	})

	t.Run("should refuse to start without a token", func(t *testing.T) {
		t.Parallel()
		// given
		getenv := environment(map[string]string{})

		// when
		_, err := parseInput("rios0rios0", "rios0rios0-bot", false, getenv)

		// then
		require.ErrorIs(t, err, errMissingToken)
	})

	t.Run("should refuse an empty owner", func(t *testing.T) {
		t.Parallel()
		// given
		owner := "  "

		// when
		_, err := parseInput(owner, "rios0rios0-bot", false, withToken)

		// then
		require.ErrorIs(t, err, errMissingOwner)
	})

	t.Run("should refuse an owner that would change the search", func(t *testing.T) {
		t.Parallel()
		// given
		owner := "rios0rios0 org:medhub-life"

		// when
		_, err := parseInput(owner, "rios0rios0-bot", false, withToken)

		// then
		require.Error(t, err)
	})
}

func TestParseLogins(t *testing.T) {
	t.Parallel()

	t.Run("should drop blank entries and collapse duplicates in their given order", func(t *testing.T) {
		t.Parallel()
		// given
		raw := " rios0rios0-bot, ,rios0rios0,RIOS0RIOS0-BOT,"

		// when
		logins, err := parseLogins(raw)

		// then
		require.NoError(t, err)
		assert.Equal(t, []string{"rios0rios0-bot", "rios0rios0"}, logins)
	})

	t.Run("should refuse a value naming no login", func(t *testing.T) {
		t.Parallel()
		// given
		raw := " , "

		// when
		_, err := parseLogins(raw)

		// then
		require.Error(t, err)
	})

	t.Run("should refuse an entry that is not a GitHub login", func(t *testing.T) {
		t.Parallel()
		// given
		raw := "rios0rios0-bot,author:someone-else"

		// when
		_, err := parseLogins(raw)

		// then
		require.Error(t, err)
	})
}
