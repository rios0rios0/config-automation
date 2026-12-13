package repositories_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	infrastructure "github.com/rios0rios0/config-automation/internal/infrastructure/repositories"
)

func TestGoYamlAutobumpConfigurationsRepository(t *testing.T) {
	t.Parallel()

	t.Run("should return the changelog_path an AutoBump configuration declares", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infrastructure.NewGoYamlAutobumpConfigurationsRepository()
		content := []byte("changelog_path: 'CHANGELOG_FORK.md'\nversioning: 'fork-dash'\n")

		// when
		path, err := repository.FindChangelogPath(content)

		// then
		require.NoError(t, err)
		assert.Equal(t, "CHANGELOG_FORK.md", path)
	})

	t.Run("should return nothing when the configuration declares no changelog_path", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infrastructure.NewGoYamlAutobumpConfigurationsRepository()
		content := []byte("skip: false\n")

		// when
		path, err := repository.FindChangelogPath(content)

		// then
		require.NoError(t, err)
		assert.Empty(t, path)
	})

	t.Run("should fail when the configuration is not YAML", func(t *testing.T) {
		t.Parallel()
		// given
		repository := infrastructure.NewGoYamlAutobumpConfigurationsRepository()
		content := []byte("changelog_path: [unclosed\n")

		// when
		_, err := repository.FindChangelogPath(content)

		// then
		require.Error(t, err)
	})
}
