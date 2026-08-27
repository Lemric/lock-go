package lock

import (
	"errors"
	"fmt"
)

var (
	ErrLockConflicted    = errors.New("lock acquired by other owner")
	ErrLockExpired       = errors.New("lock expired")
	ErrInvalidTTL        = errors.New("invalid lock TTL")
	ErrUnserializableKey = errors.New("key cannot be serialized")
	ErrUnsupportedStore  = errors.New("unsupported lock store")
	ErrTableNotFound     = errors.New("lock table not found")
)

type AcquiringError struct {
	Resource string
	Err      error
}

func (e *AcquiringError) Error() string {
	if e == nil {
		return "lock acquisition failed"
	}
	if e.Resource == "" {
		return fmt.Sprintf("lock acquisition failed: %v", e.Err)
	}
	return fmt.Sprintf("failed to acquire lock %q: %v", e.Resource, e.Err)
}

func (e *AcquiringError) Unwrap() error { return e.Err }

type ReleasingError struct {
	Resource string
	Err      error
}

func (e *ReleasingError) Error() string {
	if e == nil {
		return "lock release failed"
	}
	if e.Resource == "" {
		return fmt.Sprintf("lock release failed: %v", e.Err)
	}
	return fmt.Sprintf("failed to release lock %q: %v", e.Resource, e.Err)
}

func (e *ReleasingError) Unwrap() error { return e.Err }
