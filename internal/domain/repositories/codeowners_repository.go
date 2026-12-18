package repositories

import (
	"context"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
)

// CodeownersRepository is the port for the CODEOWNERS file the audit
// checks. Read-only by design: the policy never writes a repository's
// CODEOWNERS, which each repository gets through a pull request.
type CodeownersRepository interface {
	// FindByRepository returns what GitHub reports about the CODEOWNERS
	// file on owner/name's default branch: absent, or present with the
	// problems GitHub found in it. An error when it cannot tell.
	FindByRepository(ctx context.Context, owner, name string) (entities.Codeowners, error)
}
