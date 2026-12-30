package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/test/domain/builders"
)

func TestRepositoryQualifiedName(t *testing.T) {
	t.Parallel()

	t.Run("should join owner and name when the owner is known", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithOwner("medhub-life").WithName("guide").Build()

		// when
		qualified := repo.QualifiedName()

		// then
		assert.Equal(t, "medhub-life/guide", qualified)
	})

	t.Run("should fall back to the bare name when the owner is unknown", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithOwner("").WithName("guide").Build()

		// when
		qualified := repo.QualifiedName()

		// then
		assert.Equal(t, "guide", qualified)
	})

	t.Run("should differ between owners when two owners host the same name", func(t *testing.T) {
		t.Parallel()
		// given
		mine := builders.NewRepositoryBuilder().WithOwner("rios0rios0").WithName("guide").Build()
		theirs := builders.NewRepositoryBuilder().WithOwner("municip").WithName("guide").Build()

		// when
		mineQualified := mine.QualifiedName()
		theirsQualified := theirs.QualifiedName()

		// then
		assert.NotEqual(t, mineQualified, theirsQualified)
	})
}

func TestRepositoryProtectedBranch(t *testing.T) {
	t.Parallel()

	t.Run("should return the default branch when the repository has no main", func(t *testing.T) {
		t.Parallel()
		// given — a fork that kept its upstream's `master`.
		repo := builders.NewRepositoryBuilder().AsFork().WithDefaultBranch("master").Build()

		// when
		branch := repo.ProtectedBranch()

		// then
		assert.Equal(t, "master", branch)
	})

	t.Run("should return a working branch of a fork's own when it is the default", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().AsFork().WithDefaultBranch("reworked").Build()

		// when
		branch := repo.ProtectedBranch()

		// then
		assert.Equal(t, "reworked", branch)
	})

	t.Run("should fall back to the policy's default branch when GitHub reported none", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithDefaultBranch("").Build()

		// when
		branch := repo.ProtectedBranch()

		// then
		assert.Equal(t, entities.DesiredDefaultBranch, branch)
	})
}

func TestRepositoryIsForkActionsAllowed(t *testing.T) {
	t.Parallel()

	t.Run("should allow a fork listed by owner and name", func(t *testing.T) {
		t.Parallel()
		// given — the allowlist currently holds rios0rios0/OmniRoute.
		repo := builders.NewRepositoryBuilder().WithOwner("rios0rios0").WithName("OmniRoute").AsFork().Build()

		// when
		allowed := repo.IsForkActionsAllowed()

		// then
		assert.True(t, allowed)
	})

	t.Run("should not allow a fork of the same name under another owner", func(t *testing.T) {
		t.Parallel()
		// given — bare names collide across owners; only the listed one counts.
		repo := builders.NewRepositoryBuilder().WithOwner("medhub-life").WithName("OmniRoute").AsFork().Build()

		// when
		allowed := repo.IsForkActionsAllowed()

		// then
		assert.False(t, allowed)
	})

	t.Run("should not allow a fork that is not listed", func(t *testing.T) {
		t.Parallel()
		// given
		repo := builders.NewRepositoryBuilder().WithOwner("rios0rios0").WithName("forked").AsFork().Build()

		// when
		allowed := repo.IsForkActionsAllowed()

		// then
		assert.False(t, allowed)
	})

	t.Run("should not apply to a listed name that is not a fork", func(t *testing.T) {
		t.Parallel()
		// given — the allowlist is an exception to a fork rule only.
		repo := builders.NewRepositoryBuilder().WithOwner("rios0rios0").WithName("OmniRoute").Build()

		// when
		allowed := repo.IsForkActionsAllowed()

		// then
		assert.False(t, allowed)
	})
}
