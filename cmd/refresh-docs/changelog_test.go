package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

const (
	pendingFragment  = ".changes/unreleased/1766000000000000000-1a2b.yaml"
	refreshFragment  = ".changes/unreleased/1767000000000000000-3c4d.yaml"
	fragmentContent  = "kind: Changed\nbody: changed the exporter\ntime: 2025-12-17T19:33:20Z\n"
	changelogContent = "# Changelog\n\n## [Unreleased]\n"
)

// changelogConventions returns, for each way a repository keeps a changelog,
// the files that select it.
func changelogConventions() map[string]map[string]string {
	return map[string]map[string]string{
		"chlog": {
			".chlog.yaml": "changesDir: .changes\n", pendingFragment: fragmentContent, "CHANGELOG.md": changelogContent,
		},
		"a CHANGELOG.md": {"CHANGELOG.md": changelogContent},
		"a changelog_path": {
			".autobump.yaml": "changelog_path: 'CHANGELOG_FORK.md'\n", "CHANGELOG_FORK.md": changelogContent,
			"CHANGELOG.md": changelogContent,
		},
		"no changelog": {},
	}
}

// strayEntries returns the changelog edits a disobedient refresh could make.
func strayEntries() map[string]any {
	return map[string]any{
		pendingFragment: "kind: Removed\nbody: rewritten\n", refreshFragment: fragmentContent,
		"CHANGELOG.md":      changelogContent + "\n- refreshed `README.md`\n",
		"CHANGELOG_FORK.md": changelogContent + "\n- refreshed `README.md`\n",
	}
}

func TestRefreshBatchChangelog(t *testing.T) {
	t.Parallel()

	for convention, files := range changelogConventions() {
		t.Run("should leave every changelog edit out of the PR of a repository with "+convention, func(t *testing.T) {
			t.Parallel()
			// given
			fixture := newRefreshFixture(t)
			files["README.md"] = original
			remote := fixture.repository("stray", compliant(files))
			writes := strayEntries()
			writes["README.md"] = "Updated\n"

			// when
			run := fixture.run(writes)

			// then
			require.Equal(t, 0, run.code, run.stdout+run.stderr)
			assert.Equal(t, "M\tREADME.md", fixture.git(remote, "diff", "--name-status", "main", refreshBranch))
			require.Len(t, fixture.pullRequests.Created, 1)
			assert.Contains(t, fixture.pullRequests.Created[0].Description,
				"This PR records no changelog entry on purpose")
		})
	}

	for convention, files := range changelogConventions() {
		t.Run("should open no PR for a changelog-only edit in a repository with "+convention, func(t *testing.T) {
			t.Parallel()
			// given
			fixture := newRefreshFixture(t)
			files["README.md"] = original
			remote := fixture.repository("only", compliant(files))

			// when
			run := fixture.run(strayEntries())

			// then
			require.Equal(t, 0, run.code, run.stdout+run.stderr)
			assert.Contains(t, run.stdout, "no_drift (1): fixture/only")
			assert.Empty(t, fixture.branches(remote))
			assert.Empty(t, fixture.pullRequests.Created)
		})
	}

	for convention, files := range changelogConventions() {
		t.Run("should grant no shell and no changelog in a repository with "+convention, func(t *testing.T) {
			t.Parallel()
			// given
			fixture := newRefreshFixture(t)
			files["README.md"] = original
			fixture.repository("grants", compliant(files))

			// when
			run := fixture.run(nil)

			// then
			require.Equal(t, 0, run.code, run.stdout+run.stderr)
			arguments := fixture.record("refresh-arguments")
			assert.Contains(t, arguments, "--tools\nRead,Grep,Glob,Edit,Write\n")
			assert.Contains(t, arguments, "Edit(/README.md)")
			assert.NotContains(t, arguments, "Bash")
			assert.NotContains(t, arguments, "CHANGELOG")
			assert.NotContains(t, arguments, ".changes")
		})
	}

	t.Run("should open the PR of a host-only change without an entry", func(t *testing.T) {
		t.Parallel()
		// given
		fixture := newRefreshFixture(t).withPipelines()
		files := changelogConventions()["chlog"]
		files[".gitignore"] = "bin/\n"
		remote := fixture.repository("host", compliant(files))

		// when
		run := fixture.run(nil)

		// then
		require.Equal(t, 0, run.code, run.stdout+run.stderr)
		assert.Equal(t, "M\t.gitignore", fixture.git(remote, "diff", "--name-status", "main", refreshBranch))
		assert.NotContains(t, fixture.record("refresh-prompt"), "record it")
	})

	t.Run("should drop the fragment an earlier run left on the open PR", func(t *testing.T) {
		t.Parallel()
		// given
		fixture := newRefreshFixture(t)
		files := changelogConventions()["chlog"]
		files["README.md"] = original
		remote := fixture.repository("open", compliant(files))
		fixture.earlierRefresh("open", map[string]string{"README.md": "Older\n", refreshFragment: fragmentContent})
		fixture.pullRequests.WithOpen(entities.RefreshTarget{Organization: fixtureOwner, Name: "open"}, refreshBranch,
			entities.PullRequest{Number: 9})
		require.Equal(t, "A\t"+refreshFragment+"\nM\tREADME.md",
			fixture.git(remote, "diff", "--name-status", "main", refreshBranch))

		// when
		run := fixture.run(map[string]any{"README.md": "Updated\n"})

		// then
		require.Equal(t, 0, run.code, run.stdout+run.stderr)
		assert.Contains(t, run.stdout, "PR #9 already exists; force-push updated its diff.")
		assert.Equal(t, "M\tREADME.md", fixture.git(remote, "diff", "--name-status", "main", refreshBranch))
		assert.Equal(t, "1", fixture.git(remote, "rev-list", "--count", "main.."+refreshBranch))
	})
}
