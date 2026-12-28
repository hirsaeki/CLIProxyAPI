package auth

import (
	"context"
	"errors"
)

type authPersistenceKeyFork struct{}
type authPersistenceOriginalKeyFork struct{}

// ErrManagedFileAuthRevisionFork identifies a stale managed file policy update.
var ErrManagedFileAuthRevisionFork = errors.New("managed auth revision changed")

// ManagedFileAuthOriginalMetadataFork reads the before-image captured under the
// manager's mutation gate. Stores may only read this snapshot.
func ManagedFileAuthOriginalMetadataFork(ctx context.Context) map[string]any {
	metadata, _ := ctx.Value(authPersistenceOriginalKeyFork{}).(map[string]any)
	return metadata
}

// managedFileAuthStoreFork identifies stores with a local atomic policy write;
// mirrored stores can fail after updating their watcher-visible local copy.
type managedFileAuthStoreFork interface {
	Store
	SupportsManagedFileAuthFork() bool
}

// SupportsManagedFileAuthFork reports whether management can edit local auth policy.
func (m *Manager) SupportsManagedFileAuthFork() bool {
	if m == nil {
		return false
	}
	m.mu.RLock()
	store, ok := m.store.(managedFileAuthStoreFork)
	m.mu.RUnlock()
	return ok && store.SupportsManagedFileAuthFork()
}

var errAuthNotPersistedFork = errors.New("managed auth was not persisted")

func requireAuthPersistenceFork(ctx context.Context) bool {
	return ctx != nil && ctx.Value(authPersistenceKeyFork{}) == true
}

// ModifyPersistedFork applies a management update under the normal per-auth
// mutation gate, but does not publish a modification whose store save failed.
func (m *Manager) ModifyPersistedFork(ctx context.Context, id string, epoch uint64, edit func(*Auth) error) (*Auth, bool, error) {
	return m.Modify(context.WithValue(ctx, authPersistenceKeyFork{}, true), id, epoch, edit)
}

// RequiresManagedFileAuthSaveFork tells the built-in file store to make the
// narrowly scoped atomic edit rather than rewriting the credential record.
func RequiresManagedFileAuthSaveFork(ctx context.Context) bool {
	return requireAuthPersistenceFork(ctx)
}

// managedAuthSaveTrackerFork keeps strict managed-file policy checks out of the
// shared persistence path. A skipped save is distinct from a successful save.
type managedAuthSaveTrackerFork struct {
	Store
	saved bool
}

func (t *managedAuthSaveTrackerFork) Save(ctx context.Context, auth *Auth) (string, error) {
	managed, ok := t.Store.(managedFileAuthStoreFork)
	if !ok || !managed.SupportsManagedFileAuthFork() {
		return "", errAuthNotPersistedFork
	}
	path, err := t.Store.Save(ctx, auth)
	if err == nil && path == "" {
		return "", errAuthNotPersistedFork
	}
	t.saved = err == nil
	return path, err
}

func (t *managedAuthSaveTrackerFork) requireSaved(err *error) {
	if *err == nil && !t.saved {
		*err = errAuthNotPersistedFork
	}
}
