package main

import (
	"fmt"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// initializeCommand is the composition root: the GitHub client reads its token
// from GH_TOKEN, falling back to GITHUB_TOKEN.
func initializeCommand() (*commands.MarkAutoMergeCommand, error) {
	githubClient, err := repositories.NewGithubClient()
	if err != nil {
		return nil, fmt.Errorf("building the GitHub client: %w", err)
	}
	pullRequestsRepo := repositories.NewGoGithubOpenPullRequestsRepository(githubClient)
	return commands.NewMarkAutoMergeCommand(pullRequestsRepo), nil
}
