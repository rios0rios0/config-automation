package repositories

import (
	"context"
	"sync"
	"time"

	"github.com/rios0rios0/config-automation/internal/domain/entities"
	"github.com/rios0rios0/config-automation/internal/domain/repositories"
)

// ActivityRead is one FindActivitySince call, as the command made it.
type ActivityRead struct {
	Repository string
	Since      time.Time
}

// InMemoryDefaultBranchActivityRepository is the in-memory double for
// repositories.DefaultBranchActivityRepository. It answers each repository,
// keyed by its qualified name, with the activity or the error seeded for it,
// and an empty, non-Empty activity otherwise; it records every read.
type InMemoryDefaultBranchActivityRepository struct {
	mutex      sync.Mutex
	activities map[string]entities.DefaultBranchActivity
	errors     map[string]error
	reads      []ActivityRead
}

// NewInMemoryDefaultBranchActivityRepository builds an empty double.
func NewInMemoryDefaultBranchActivityRepository() *InMemoryDefaultBranchActivityRepository {
	return &InMemoryDefaultBranchActivityRepository{
		activities: make(map[string]entities.DefaultBranchActivity),
		errors:     make(map[string]error),
	}
}

// Ensure the interface is satisfied at compile time.
var _ repositories.DefaultBranchActivityRepository = (*InMemoryDefaultBranchActivityRepository)(nil)

// WithActivity seeds the activity read for its repository.
func (r *InMemoryDefaultBranchActivityRepository) WithActivity(
	activity entities.DefaultBranchActivity,
) *InMemoryDefaultBranchActivityRepository {
	r.activities[activity.Repository.QualifiedName()] = activity
	return r
}

// WithError makes the repository's read fail with err.
func (r *InMemoryDefaultBranchActivityRepository) WithError(
	repository entities.Repository,
	err error,
) *InMemoryDefaultBranchActivityRepository {
	r.errors[repository.QualifiedName()] = err
	return r
}

// Reads returns the reads made so far, in order.
func (r *InMemoryDefaultBranchActivityRepository) Reads() []ActivityRead {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return append([]ActivityRead(nil), r.reads...)
}

// FindActivitySince answers what was seeded for the repository.
func (r *InMemoryDefaultBranchActivityRepository) FindActivitySince(
	_ context.Context,
	repo entities.Repository,
	since time.Time,
) (entities.DefaultBranchActivity, error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	key := repo.QualifiedName()
	r.reads = append(r.reads, ActivityRead{Repository: key, Since: since})
	if err, failing := r.errors[key]; failing {
		return entities.DefaultBranchActivity{}, err
	}
	if activity, seeded := r.activities[key]; seeded {
		return activity, nil
	}
	return entities.DefaultBranchActivity{Repository: repo, Since: since}, nil
}
