package builders

import "github.com/rios0rios0/config-automation/internal/domain/entities"

// RepositoryBuilder constructs entities.Repository values for tests with
// a fluent API. Defaults mimic a fresh public repo in the rios0rios0
// account (no settings applied yet).
type RepositoryBuilder struct {
	repo entities.Repository
}

// NewRepositoryBuilder returns a builder seeded with sensible defaults.
func NewRepositoryBuilder() *RepositoryBuilder {
	return &RepositoryBuilder{
		repo: entities.Repository{
			Name:          "example",
			Owner:         "rios0rios0",
			Visibility:    "public",
			Private:       false,
			Fork:          false,
			Archived:      false,
			DefaultBranch: "main",
			Settings: entities.RepositorySettings{
				AllowSquashMerge: true,
				AllowRebaseMerge: true,
				AllowMergeCommit: true,
				// AllowUpdateBranch stays false: GitHub's own default for a
				// fresh repo, which is what these defaults mimic.
				AllowUpdateBranch: false,
			},
		},
	}
}

func (b *RepositoryBuilder) WithName(name string) *RepositoryBuilder {
	b.repo.Name = name
	return b
}

func (b *RepositoryBuilder) WithOwner(owner string) *RepositoryBuilder {
	b.repo.Owner = owner
	return b
}

// WithDefaultBranch sets the branch GitHub reports as the default, which
// is the branch the policy protects; a fork may have no `main` at all.
func (b *RepositoryBuilder) WithDefaultBranch(branch string) *RepositoryBuilder {
	b.repo.DefaultBranch = branch
	return b
}

func (b *RepositoryBuilder) AsPrivate() *RepositoryBuilder {
	b.repo.Private = true
	b.repo.Visibility = "private"
	return b
}

func (b *RepositoryBuilder) AsFork() *RepositoryBuilder {
	b.repo.Fork = true
	return b
}

func (b *RepositoryBuilder) AsArchived() *RepositoryBuilder {
	b.repo.Archived = true
	return b
}

func (b *RepositoryBuilder) WithSettings(settings entities.RepositorySettings) *RepositoryBuilder {
	b.repo.Settings = settings
	return b
}

func (b *RepositoryBuilder) WithCompliantSettings() *RepositoryBuilder {
	b.repo.Settings = entities.DesiredRepoSettings()
	return b
}

func (b *RepositoryBuilder) Build() entities.Repository {
	return b.repo
}
