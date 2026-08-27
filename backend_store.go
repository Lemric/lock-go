package lock

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"
)

const backendRetryInterval = time.Millisecond

type backendStore struct {
	backend            LeaseBackend
	stateKey           string
	tokenNamespace     [sha256.Size]byte
	resourcePrefix     string
	defaultTTL         time.Duration
	minimumTTL         time.Duration
	markUnserializable bool
	conflictMessage    string
}

func newBackendStore(backend LeaseBackend, stateKey, resourcePrefix string, defaultTTL, minimumTTL time.Duration) (*backendStore, error) {
	if backend == nil {
		return nil, fmt.Errorf("lock: nil lease backend")
	}
	if defaultTTL < 0 || (defaultTTL > 0 && defaultTTL < minimumTTL) {
		return nil, ErrInvalidTTL
	}
	return &backendStore{
		backend:        backend,
		stateKey:       stateKey,
		tokenNamespace: sha256.Sum256([]byte(stateKey)),
		resourcePrefix: resourcePrefix,
		defaultTTL:     defaultTTL,
		minimumTTL:     minimumTTL,
	}, nil
}

func (s *backendStore) Save(key *Key) error {
	return s.acquire(context.Background(), key, BackendWrite)
}

func (s *backendStore) SaveRead(key *Key) error {
	return s.acquire(context.Background(), key, BackendRead)
}

func (s *backendStore) WaitAndSave(ctx context.Context, key *Key) error {
	return s.waitAndAcquire(ctx, key, BackendWrite)
}

func (s *backendStore) WaitAndSaveRead(ctx context.Context, key *Key) error {
	return s.waitAndAcquire(ctx, key, BackendRead)
}

func (s *backendStore) acquire(ctx context.Context, key *Key, mode BackendLockMode) error {
	if key == nil {
		return fmt.Errorf("lock: nil key")
	}
	resource, _, expired := key.identitySnapshot()
	if expired {
		_ = s.Delete(key)
		return ErrLockExpired
	}
	token := s.token(key)
	err := s.backend.Acquire(ctx, s.resource(resource), token, mode, s.defaultTTL, false)
	if err != nil {
		if errors.Is(err, ErrLockConflicted) && s.conflictMessage != "" {
			return fmt.Errorf("%s: %w", s.conflictMessage, err)
		}
		return err
	}
	if s.markUnserializable {
		key.MarkUnserializable()
	}
	return nil
}

func (s *backendStore) waitAndAcquire(ctx context.Context, key *Key, mode BackendLockMode) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.acquire(ctx, key, mode)
	if err == nil || !errors.Is(err, ErrLockConflicted) {
		return err
	}
	ticker := time.NewTicker(backendRetryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			err = s.acquire(ctx, key, mode)
			if err == nil || !errors.Is(err, ErrLockConflicted) {
				return err
			}
		}
	}
}

func (s *backendStore) Delete(key *Key) error {
	if key == nil {
		return nil
	}
	token, ok := s.existingToken(key)
	if !ok {
		return nil
	}
	resource, _, _ := key.identitySnapshot()
	return s.backend.Delete(context.Background(), s.resource(resource), token)
}

func (s *backendStore) Exists(key *Key) (bool, error) {
	if key == nil || key.Expired() {
		return false, nil
	}
	token, ok := s.existingToken(key)
	if !ok {
		return false, nil
	}
	resource, _, _ := key.identitySnapshot()
	return s.backend.Exists(context.Background(), s.resource(resource), token)
}

func (s *backendStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	if ttl <= 0 || ttl < s.minimumTTL {
		return ErrInvalidTTL
	}
	expiresAt := time.Now().Add(ttl)
	token, ok := s.existingToken(key)
	if !ok {
		return ErrLockConflicted
	}
	resource, _, _ := key.identitySnapshot()
	if err := s.backend.Refresh(context.Background(), s.resource(resource), token, ttl); err != nil {
		return err
	}
	remaining := time.Until(expiresAt)
	key.ReduceLifetime(remaining)
	if remaining <= 0 || key.Expired() {
		_ = s.backend.Delete(context.Background(), s.resource(resource), token)
		return ErrLockExpired
	}
	return nil
}

func (s *backendStore) token(key *Key) string {
	if token, ok := s.existingToken(key); ok {
		return token
	}
	return key.ownershipToken(s.stateKey, s.tokenNamespace)
}

func (s *backendStore) existingToken(key *Key) (string, bool) {
	if token, ok := key.cachedOwnershipToken(s.stateKey); ok {
		return token, true
	}
	// Accept ownership state produced by the previous Go wire format. This
	// keeps normalized keys transferable across the optimized implementation.
	value, ok := key.State(s.stateKey)
	if !ok {
		return "", false
	}
	token, ok := value.(string)
	if !ok || token == "" {
		return "", false
	}
	return key.adoptOwnershipToken(s.stateKey, token), true
}

func (s *backendStore) resource(resource string) string {
	if s.resourcePrefix == "" {
		return resource
	}
	return s.resourcePrefix + resource
}
