package lock

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

const retryInterval = time.Millisecond

type Lock struct {
	mu sync.Mutex

	key         *Key
	store       Store
	ttl         time.Duration
	autoRelease bool
	dirty       bool
	logger      *slog.Logger
}

func NewLock(key *Key, store Store, ttl time.Duration, autoRelease bool) *Lock {
	return &Lock{key: key, store: store, ttl: ttl, autoRelease: autoRelease}
}

func (l *Lock) SetLogger(logger *slog.Logger) {
	l.mu.Lock()
	l.logger = logger
	l.mu.Unlock()
}

func (l *Lock) Acquire(ctx context.Context, blocking bool) (bool, error) {
	return l.acquire(ctx, blocking, false)
}

func (l *Lock) AcquireRead(ctx context.Context, blocking bool) (bool, error) {
	if _, ok := l.store.(SharedStore); !ok {
		return l.Acquire(ctx, blocking)
	}
	return l.acquire(ctx, blocking, true)
}

func (l *Lock) acquire(ctx context.Context, blocking, read bool) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	l.key.ResetLifetime()

	operation := func() error {
		if read {
			return l.store.(SharedStore).SaveRead(l.key)
		}
		return l.store.Save(l.key)
	}

	var err error
	if blocking {
		switch store := l.store.(type) {
		case BlockingSharedStore:
			if read {
				err = store.WaitAndSaveRead(ctx, l.key)
			} else {
				err = store.WaitAndSave(ctx, l.key)
			}
		case BlockingStore:
			if read {
				// A store that can block only exclusive locks is also the
				// fallback for stores that block only exclusive acquisition.
				err = store.WaitAndSave(ctx, l.key)
			} else {
				err = store.WaitAndSave(ctx, l.key)
			}
		default:
			err = retryConflicts(ctx, operation)
		}
	} else {
		err = operation()
	}

	if err != nil {
		l.setDirty(false)
		if errors.Is(err, ErrLockConflicted) {
			if blocking {
				return false, err
			}
			return false, nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return false, err
		}
		return false, &AcquiringError{Resource: l.key.String(), Err: err}
	}

	l.setDirty(true)
	if l.ttl > 0 {
		if err := l.Refresh(0); err != nil {
			return false, err
		}
	}
	if l.key.Expired() {
		_ = l.Release()
		return false, ErrLockExpired
	}
	return true, nil
}

func retryConflicts(ctx context.Context, operation func() error) error {
	err := operation()
	if !errors.Is(err, ErrLockConflicted) {
		return err
	}
	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			err = operation()
			if !errors.Is(err, ErrLockConflicted) {
				return err
			}
		}
	}
}

func (l *Lock) Refresh(ttl time.Duration) error {
	if ttl == 0 {
		ttl = l.ttl
	}
	if ttl <= 0 {
		return ErrInvalidTTL
	}
	l.key.ResetLifetime()
	err := l.store.PutOffExpiration(l.key, ttl)
	if err != nil {
		l.setDirty(false)
		if errors.Is(err, ErrLockConflicted) {
			return err
		}
		return &AcquiringError{Resource: l.key.String(), Err: err}
	}
	l.setDirty(true)
	if l.key.Expired() {
		_ = l.Release()
		return ErrLockExpired
	}
	return nil
}

func (l *Lock) IsAcquired() (bool, error) {
	owned, err := l.store.Exists(l.key)
	if err == nil {
		l.setDirty(owned)
	}
	return owned, err
}

func (l *Lock) Release() error {
	if err := l.store.Delete(l.key); err != nil {
		wrapped := &ReleasingError{Resource: l.key.String(), Err: err}
		l.log(slog.LevelWarn, "failed to release lock")
		return wrapped
	}
	l.setDirty(false)
	owned, err := l.store.Exists(l.key)
	if err != nil {
		wrapped := &ReleasingError{Resource: l.key.String(), Err: err}
		l.log(slog.LevelWarn, "failed to release lock")
		return wrapped
	}
	if owned {
		wrapped := &ReleasingError{Resource: l.key.String(), Err: ErrLockConflicted}
		l.log(slog.LevelWarn, "failed to release lock")
		return wrapped
	}
	l.log(slog.LevelDebug, "successfully released lock")
	return nil
}

func (l *Lock) Close() error {
	l.mu.Lock()
	autoRelease, dirty := l.autoRelease, l.dirty
	l.mu.Unlock()
	if !autoRelease || !dirty {
		return nil
	}
	owned, err := l.IsAcquired()
	if err != nil || !owned {
		return err
	}
	return l.Release()
}

func (l *Lock) Expired() bool { return l.key.Expired() }

func (l *Lock) RemainingLifetime() (time.Duration, bool) {
	return l.key.RemainingLifetime()
}

func (l *Lock) setDirty(dirty bool) {
	l.mu.Lock()
	l.dirty = dirty
	l.mu.Unlock()
}

func (l *Lock) log(level slog.Level, message string) {
	l.mu.Lock()
	logger := l.logger
	l.mu.Unlock()
	if logger != nil {
		logger.Log(context.Background(), level, message, "resource", l.key.String())
	}
}

type NoLock struct{}

func (NoLock) Acquire(context.Context, bool) (bool, error)     { return true, nil }
func (NoLock) AcquireRead(context.Context, bool) (bool, error) { return true, nil }
func (NoLock) Refresh(time.Duration) error                     { return nil }
func (NoLock) IsAcquired() (bool, error)                       { return true, nil }
func (NoLock) Release() error                                  { return nil }
func (NoLock) Close() error                                    { return nil }
func (NoLock) Expired() bool                                   { return false }
func (NoLock) RemainingLifetime() (time.Duration, bool)        { return 0, false }
