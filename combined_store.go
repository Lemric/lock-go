package lock

import (
	"fmt"
	"time"
)

type CombinedStore struct {
	stores   []Store
	strategy Strategy
}

func NewCombinedStore(stores []Store, strategy Strategy) (*CombinedStore, error) {
	if len(stores) == 0 {
		return nil, fmt.Errorf("combined store: at least one store is required")
	}
	if strategy == nil {
		return nil, fmt.Errorf("combined store: strategy is required")
	}
	copyStores := make([]Store, len(stores))
	for i, store := range stores {
		if store == nil {
			return nil, fmt.Errorf("combined store: store %d is nil", i)
		}
		copyStores[i] = store
	}
	return &CombinedStore{stores: copyStores, strategy: strategy}, nil
}

func (s *CombinedStore) Save(key *Key) error {
	return s.save(key, false)
}

func (s *CombinedStore) SaveRead(key *Key) error {
	return s.save(key, true)
}

func (s *CombinedStore) save(key *Key, read bool) error {
	successes, failures := 0, 0
	for _, store := range s.stores {
		var err error
		if read {
			if shared, ok := store.(SharedStore); ok {
				err = shared.SaveRead(key)
			} else {
				err = store.Save(key)
			}
		} else {
			err = store.Save(key)
		}
		if err == nil {
			successes++
		} else {
			failures++
		}
		if !s.strategy.CanBeMet(failures, len(s.stores)) {
			break
		}
	}
	if key.Expired() {
		return ErrLockExpired
	}
	if s.strategy.IsMet(successes, len(s.stores)) {
		return nil
	}
	_ = s.Delete(key)
	return ErrLockConflicted
}

func (s *CombinedStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	successes, failures := 0, 0
	expiresAt := time.Now().Add(ttl)
	for _, store := range s.stores {
		adjusted := time.Until(expiresAt)
		if adjusted <= 0 {
			key.ReduceLifetime(0)
			break
		}
		if err := store.PutOffExpiration(key, adjusted); err != nil {
			failures++
		} else {
			successes++
		}
		if !s.strategy.CanBeMet(failures, len(s.stores)) {
			break
		}
	}
	if key.Expired() {
		return ErrLockExpired
	}
	if s.strategy.IsMet(successes, len(s.stores)) {
		return nil
	}
	_ = s.Delete(key)
	return ErrLockConflicted
}

func (s *CombinedStore) Delete(key *Key) error {
	for _, store := range s.stores {
		_ = store.Delete(key)
	}
	return nil
}

func (s *CombinedStore) Exists(key *Key) (bool, error) {
	successes, failures := 0, 0
	for _, store := range s.stores {
		exists, err := store.Exists(key)
		if err == nil && exists {
			successes++
		} else {
			failures++
		}
		if s.strategy.IsMet(successes, len(s.stores)) {
			return true, nil
		}
		// A failed backend call is counted as a failed vote, but the remaining
		// stores are still queried, tolerating a temporarily unavailable
		// member while evaluating ownership.
		if err != nil {
			continue
		}
		if !s.strategy.CanBeMet(failures, len(s.stores)) {
			return false, nil
		}
	}
	return false, nil
}
