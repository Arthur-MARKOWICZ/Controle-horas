package holidays

import (
	"context"
	"sync"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
)

// MessageOrganizationNotFound is the 404 raised when a created user has no root in the tree.
const MessageOrganizationNotFound = "Organization not found for this user"

const defaultMaxResolverEntries = 5_000

// RootFinder is what the resolver needs from the user repository (UserRepository.findOrganizationRootId).
// It returns nil when the creation tree has no root. *users.Repository satisfies it.
type RootFinder interface {
	FindOrganizationRootID(ctx context.Context, userID string) (*string, error)
}

// OrganizationResolver ports organization-resolver.ts.
//
// There is no organizations table: an organization is the root of the created_by_id tree, the
// ADMIN created by public registration. created_by_id is written once and never updated, so the
// answer is cached without a TTL; the cache is cleared whole when it reaches its limit.
// Safe for concurrent use.
type OrganizationResolver struct {
	users      RootFinder
	maxEntries int
	mutex      sync.Mutex
	cache      map[string]string
}

func NewOrganizationResolver(users RootFinder) *OrganizationResolver {
	return NewOrganizationResolverWithLimit(users, defaultMaxResolverEntries)
}

func NewOrganizationResolverWithLimit(users RootFinder, maxEntries int) *OrganizationResolver {
	return &OrganizationResolver{users: users, maxEntries: maxEntries, cache: map[string]string{}}
}

// RootIDOf returns the id of the root administrator of the user's organization.
func (r *OrganizationResolver) RootIDOf(ctx context.Context, user domain.User) (string, error) {
	if user.CreatedByID == nil || *user.CreatedByID == "" {
		return user.ID, nil
	}
	r.mutex.Lock()
	cached := r.cache[user.ID]
	r.mutex.Unlock()
	if cached != "" {
		return cached, nil
	}

	rootID, err := r.users.FindOrganizationRootID(ctx, user.ID)
	if err != nil {
		return "", err
	}
	if rootID == nil || *rootID == "" {
		return "", apperr.NotFound(MessageOrganizationNotFound)
	}
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if len(r.cache) >= r.maxEntries {
		clear(r.cache)
	}
	r.cache[user.ID] = *rootID
	return *rootID, nil
}
