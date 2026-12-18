package main

import (
	"fmt"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

// initializeCommand is the composition root: one GitHub client, reading its
// token from GH_TOKEN and falling back to GITHUB_TOKEN, serves the listing the
// harden-repos phases use and the default-branch reads.
func initializeCommand() (*commands.AuditDefaultBranchesCommand, error) {
	githubClient, err := repositories.NewGithubClient()
	if err != nil {
		return nil, fmt.Errorf("building the GitHub client: %w", err)
	}
	reposRepo := repositories.NewGoGithubRepositoriesRepository(githubClient)
	activityRepo := repositories.NewGoGithubDefaultBranchActivityRepository(githubClient)
	return commands.NewAuditDefaultBranchesCommand(reposRepo, activityRepo), nil
}
