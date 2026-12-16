package commands_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/commands"
	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
	doubles "github.com/rios0rios0/config-automation/test/domain/doubles/repositories"
)

func TestListTargetRepositoriesCommand(t *testing.T) {
	t.Parallel()

	t.Run("should return non-fork non-archived repos only", func(t *testing.T) {
		t.Parallel()
		// given
		live := builders.NewRepositoryBuilder().WithName("live").Build()
		fork := builders.NewRepositoryBuilder().WithName("forked").AsFork().Build()
		archived := builders.NewRepositoryBuilder().WithName("cold").AsArchived().Build()
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(live, fork, archived)
		command := commands.NewListTargetRepositoriesCommand(reposRepo)

		var received []entities.Repository

		// when
		command.Execute(
			context.TODO(),
			commands.ListTargetRepositoriesInput{Owner: "rios0rios0"},
			commands.ListTargetRepositoriesListeners{
				OnSuccess: func(repos []entities.Repository) { received = repos },
				OnError:   func(err error) { t.Fatalf("unexpected error: %v", err) },
			},
		)

		// then
		require.Len(t, received, 1)
		assert.Equal(t, "live", received[0].Name)
	})

	t.Run("should return an empty slice when the owner has no live repos", func(t *testing.T) {
		t.Parallel()
		// given
		fork := builders.NewRepositoryBuilder().WithName("forked").AsFork().Build()
		reposRepo := doubles.NewInMemoryRepositoriesRepository().WithRepos(fork)
		command := commands.NewListTargetRepositoriesCommand(reposRepo)

		var received []entities.Repository

		// when
		command.Execute(
			context.TODO(),
			commands.ListTargetRepositoriesInput{Owner: "rios0rios0"},
			commands.ListTargetRepositoriesListeners{
				OnSuccess: func(repos []entities.Repository) { received = repos },
				OnError:   func(err error) { t.Fatalf("unexpected error: %v", err) },
			},
		)

		// then
		assert.Empty(t, received)
	})
	t.Run("should list as the owner itself when the login differs only in case", func(t *testing.T) {
		t.Parallel()
		// given
		reposRepo := doubles.NewInMemoryRepositoriesRepository()
		reposRepo.AuthenticatedLogin = "Rios0rios0"
		command := commands.NewListTargetRepositoriesCommand(reposRepo)

		// when
		command.Execute(
			context.TODO(),
			commands.ListTargetRepositoriesInput{Owner: "rios0rios0"},
			commands.ListTargetRepositoriesListeners{
				OnSuccess: func(_ []entities.Repository) {},
				OnError:   func(err error) { t.Fatalf("unexpected error: %v", err) },
			},
		)

		// then
		require.Len(t, reposRepo.Listings, 1)
		assert.True(t, reposRepo.Listings[0].Authenticated)
	})

	t.Run("should list as another user when the token belongs to a collaborator", func(t *testing.T) {
		t.Parallel()
		// given
		reposRepo := doubles.NewInMemoryRepositoriesRepository()
		reposRepo.AuthenticatedLogin = "rios0rios0-bot"
		command := commands.NewListTargetRepositoriesCommand(reposRepo)

		// when
		command.Execute(
			context.TODO(),
			commands.ListTargetRepositoriesInput{Owner: "rios0rios0"},
			commands.ListTargetRepositoriesListeners{
				OnSuccess: func(_ []entities.Repository) {},
				OnError:   func(err error) { t.Fatalf("unexpected error: %v", err) },
			},
		)

		// then
		require.Len(t, reposRepo.Listings, 1)
		assert.Equal(t, "rios0rios0", reposRepo.Listings[0].Owner)
		assert.False(t, reposRepo.Listings[0].Authenticated)
	})
}
