package main

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	declaredChangelog = "CHANGELOG_FORK.md"
	upstreamChangelog = "# Upstream changelog\n"
	declaredEntry     = "# Changelog\n\n## [Unreleased]\n\n### Changed\n\n- refreshed `README.md`\n"
)

// declaringRepository returns the files of a repository whose AutoBump
// configuration points changelog_path at value, beside an upstream
// CHANGELOG.md.
func declaringRepository(value string) map[string]string {
	return compliant(map[string]string{
		".autobump.yaml": "changelog_path: '" + value + "'\n",
		"CHANGELOG.md":   upstreamChangelog,
		"README.md":      original,
	})
}

func TestRefreshBatchChangelogPath(t *testing.T) {
	t.Parallel()

	t.Run("should record the refresh in the changelog_path file and leave CHANGELOG.md alone", func(t *testing.T) {
		t.Parallel()
		// given
		fixture := newRefreshFixture(t)
		files := declaringRepository(declaredChangelog)
		files[declaredChangelog] = "# Changelog\n"
		remote := fixture.repository("declared", files)

		// when
		run := fixture.run(map[string]any{
			"README.md": "Updated\n", declaredChangelog: declaredEntry, "CHANGELOG.md": "- stray entry\n",
		})

		// then
		require.Equal(t, 0, run.code, run.stdout+run.stderr)
		assert.Contains(t, run.stdout,
			"--> changelog convention: changelog (CHANGELOG_FORK.md, from changelog_path)\n")
		assert.Contains(t, fixture.record("refresh-prompt"), "`CHANGELOG_FORK.md`")
		assert.Equal(t, "# Changelog\n\n## [Unreleased]\n\n### Changed\n\n- refreshed `README.md`",
			fixture.show(remote, declaredChangelog))
		assert.Equal(t, "# Upstream changelog", fixture.show(remote, "CHANGELOG.md"))
	})

	t.Run("should record nothing when the changelog_path file cannot be used", func(t *testing.T) {
		t.Parallel()
		for name, value := range map[string]string{
			"missing":  declaredChangelog,
			"escaping": "../CHANGELOG.md",
			"absolute": "/etc/CHANGELOG.md",
			"pattern":  "CHANGELOG*.md",
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				// given
				fixture := newRefreshFixture(t)
				remote := fixture.repository(name, declaringRepository(value))

				// when
				run := fixture.run(map[string]any{"README.md": "Updated\n", "CHANGELOG.md": "- stray entry\n"})

				// then
				require.Equal(t, 0, run.code, run.stdout+run.stderr)
				assert.Contains(t, run.stdout, "changelog_path")
				assert.Contains(t, run.stdout, "--> changelog convention: none\n")
				assert.Equal(t, "Updated", fixture.show(remote, "README.md"))
				assert.Equal(t, "# Upstream changelog", fixture.show(remote, "CHANGELOG.md"))
			})
		}
	})

	t.Run("should record nothing when the changelog_path file is a symlink", func(t *testing.T) {
		t.Parallel()
		// given
		fixture := newRefreshFixture(t)
		remote := fixture.linkedRepository("linked", declaringRepository(declaredChangelog),
			map[string]string{declaredChangelog: "CHANGELOG.md"})

		// when
		run := fixture.run(map[string]any{"README.md": "Updated\n"})

		// then
		require.Equal(t, 0, run.code, run.stdout+run.stderr)
		assert.Contains(t, run.stdout, "--> changelog convention: none\n")
		assert.Equal(t, "# Upstream changelog", fixture.show(remote, "CHANGELOG.md"))
	})

	t.Run("should keep writing a chlog fragment when the repository also declares changelog_path", func(t *testing.T) {
		t.Parallel()
		// given
		fixture := newRefreshFixture(t)
		files, path, content := changelogEntry("chlog", "recorded the refresh")
		maps.Copy(files, declaringRepository(declaredChangelog))
		files[declaredChangelog] = "# Changelog\n"
		remote := fixture.repository("both", files)

		// when
		run := fixture.run(map[string]any{"README.md": "Updated\n", path: content})

		// then
		require.Equal(t, 0, run.code, run.stdout+run.stderr)
		assert.Contains(t, run.stdout, "--> changelog convention: chlog\n")
		assert.Equal(t, "# Changelog", fixture.show(remote, declaredChangelog))
	})
}
