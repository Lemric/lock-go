package lock

import (
	"context"
	"time"
)

type Store interface {
	Save(*Key) error
	Delete(*Key) error
	Exists(*Key) (bool, error)
	PutOffExpiration(*Key, time.Duration) error
}

type SharedStore interface {
	Store
	SaveRead(*Key) error
}

type BlockingStore interface {
	Store
	WaitAndSave(context.Context, *Key) error
}

type BlockingSharedStore interface {
	SharedStore
	BlockingStore
	WaitAndSaveRead(context.Context, *Key) error
}

type Strategy interface {
	IsMet(successes, total int) bool
	CanBeMet(failures, total int) bool
}

type BackendLockMode uint8

const (
	BackendWrite BackendLockMode = iota
	BackendRead
)

type LeaseBackend interface {
	Acquire(ctx context.Context, resource, token string, mode BackendLockMode, ttl time.Duration, blocking bool) error
	Delete(ctx context.Context, resource, token string) error
	Exists(ctx context.Context, resource, token string) (bool, error)
	Refresh(ctx context.Context, resource, token string, ttl time.Duration) error
}

type Locker interface {
	Acquire(context.Context, bool) (bool, error)
	Refresh(time.Duration) error
	IsAcquired() (bool, error)
	Release() error
	Expired() bool
	RemainingLifetime() (time.Duration, bool)
}

type SharedLocker interface {
	Locker
	AcquireRead(context.Context, bool) (bool, error)
}
