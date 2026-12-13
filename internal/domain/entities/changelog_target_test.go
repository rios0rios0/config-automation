package entities_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

func TestValidateChangelogPath(t *testing.T) {
	t.Parallel()

	t.Run("should accept a relative path inside the repository and clean it", func(t *testing.T) {
		t.Parallel()
		for given, expected := range map[string]string{
			"CHANGELOG_FORK.md":         "CHANGELOG_FORK.md",
			"./docs/CHANGELOG.md":       "docs/CHANGELOG.md",
			"docs/../CHANGELOG-fork.md": "CHANGELOG-fork.md",
			"packages/api/CHANGELOG.md": "packages/api/CHANGELOG.md",
		} {
			// when
			path, err := entities.ValidateChangelogPath(given)

			// then
			require.NoError(t, err, given)
			assert.Equal(t, expected, path, given)
		}
	})

	t.Run("should reject a path that leaves the repository or widens the edit grant", func(t *testing.T) {
		t.Parallel()
		for _, given := range []string{
			"", ".", "/etc/passwd", "../CHANGELOG.md", "docs/../../CHANGELOG.md", "..",
			"CHANGELOG*.md", "CHANGELOG?.md", "docs/[a]/CHANGELOG.md", "docs/**", "CHANGE LOG.md",
			"C:\\CHANGELOG.md", "CHANGELOG.md)", ".git/config", "sub/.git/config", "a/b/.git/HEAD",
		} {
			// when
			_, err := entities.ValidateChangelogPath(given)

			// then
			assert.Error(t, err, given)
		}
	})
}

func TestChangelog(t *testing.T) {
	t.Parallel()

	t.Run("should grant, stage and describe CHANGELOG.md when no other file is declared", func(t *testing.T) {
		t.Parallel()
		// given
		changelog := entities.Changelog{Mode: entities.ChangelogFileMode}

		// when / then
		assert.Equal(t, "Edit(/CHANGELOG.md)", changelog.Grant())
		assert.Equal(t, []string{"CHANGELOG.md"}, changelog.StagePaths())
		assert.Equal(t, entities.ChangelogFileMode.Note(), changelog.Note())
		assert.Equal(t, "changelog", changelog.Describe())
	})

	t.Run("should grant, stage and describe only the declared file", func(t *testing.T) {
		t.Parallel()
		// given
		changelog := entities.Changelog{Mode: entities.ChangelogFileMode, File: "CHANGELOG_FORK.md"}

		// when / then
		assert.Equal(t, "Edit(/CHANGELOG_FORK.md)", changelog.Grant())
		assert.Equal(t, []string{"CHANGELOG_FORK.md"}, changelog.StagePaths())
		assert.Contains(t, changelog.Note(), "`CHANGELOG_FORK.md`")
		assert.Contains(t, changelog.Note(), "Do not edit `CHANGELOG.md`")
		assert.Equal(t, "changelog (CHANGELOG_FORK.md, from changelog_path)", changelog.Describe())
	})

	t.Run("should keep the chlog and none conventions as they are, whatever file is declared", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []entities.ChangelogMode{entities.ChangelogChlog, entities.ChangelogNone} {
			// given
			changelog := entities.Changelog{Mode: mode, File: "CHANGELOG_FORK.md"}

			// when / then
			assert.Equal(t, mode.Grant(), changelog.Grant())
			assert.Equal(t, mode.StagePaths(), changelog.StagePaths())
			assert.Equal(t, mode.Note(), changelog.Note())
			assert.Equal(t, string(mode), changelog.Describe())
		}
	})
}

func TestAutobumpConfigFiles(t *testing.T) {
	t.Parallel()

	t.Run("should list the files AutoBump reads, in its priority order", func(t *testing.T) {
		t.Parallel()
		// given / when / then
		assert.Equal(t, []string{".autobump.yaml", ".autobump.yml", "autobump.yaml", "autobump.yml"},
			entities.AutobumpConfigFiles())
	})
}
