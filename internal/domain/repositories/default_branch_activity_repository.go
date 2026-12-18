package repositories

import (
	"context"
	"time"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// DefaultBranchActivityRepository is the port the default-branch audit reads
// through. Implementations live in internal/infrastructure/repositories.
type DefaultBranchActivityRepository interface {
	// FindActivitySince returns what reached the repository's default branch
	// since `since`: every commit committed there since then, each with the
	// pull requests merged into that branch that introduced it, and every
	// pull request merged into it since then. A repository without a default
	// branch returns an activity marked Empty. An answer that could only be
	// read in part is an error, never a shorter activity.
	FindActivitySince(
		ctx context.Context,
		repo entities.Repository,
		since time.Time,
	) (entities.DefaultBranchActivity, error)
}
