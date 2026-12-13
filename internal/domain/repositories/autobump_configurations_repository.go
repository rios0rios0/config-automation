package repositories

// AutobumpConfigurationsRepository is the port to the format of a
// repository's own AutoBump configuration (`.autobump.yaml` and its
// alternatives). Implementations live in internal/infrastructure/repositories.
type AutobumpConfigurationsRepository interface {
	// FindChangelogPath returns the `changelog_path` the configuration content
	// declares, as written, or "" when it declares none. It fails when the
	// content is not a configuration it can read. The value is the refreshed
	// repository's, so the caller validates it before using it.
	FindChangelogPath(content []byte) (string, error)
}
