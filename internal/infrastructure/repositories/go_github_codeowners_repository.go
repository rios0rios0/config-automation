package repositories

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/go-github/v93/github"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// GoGithubCodeownersRepository implements repositories.CodeownersRepository
// with go-github's REST client. The endpoint answers an anonymous request
// on a public repository, the only kind the CODEOWNERS audit covers, so
// the audit's read-only token should need no permission for it.
type GoGithubCodeownersRepository struct {
	client *github.Client
}

// NewGoGithubCodeownersRepository is the constructor the composition root calls.
func NewGoGithubCodeownersRepository(client *github.Client) *GoGithubCodeownersRepository {
	return &GoGithubCodeownersRepository{client: client}
}

var _ repositories.CodeownersRepository = (*GoGithubCodeownersRepository)(nil)

// FindByRepository reads `GET /repos/{owner}/{repo}/codeowners/errors` on
// the default branch. GitHub answers 404 when the repository has no
// CODEOWNERS file in any of the places it looks (`.github/`, the root,
// `docs/`), and 200 with the problems it found otherwise, an empty list
// for a valid file.
func (r GoGithubCodeownersRepository) FindByRepository(
	ctx context.Context,
	owner, name string,
) (entities.Codeowners, error) {
	result, _, err := r.client.Repositories.GetCodeownersErrors(ctx, owner, name, nil)
	if err != nil {
		if isStatusCode(err, http.StatusNotFound) {
			return entities.Codeowners{Present: false}, nil
		}
		return entities.Codeowners{}, err
	}
	codeowners := entities.Codeowners{Present: true, Errors: []string{}}
	if result == nil {
		return codeowners, nil
	}
	for _, problem := range result.Errors {
		if problem == nil {
			continue
		}
		codeowners.Errors = append(codeowners.Errors,
			fmt.Sprintf("%s:%d: %s", problem.Path, problem.Line, problem.Kind))
	}
	return codeowners, nil
}
