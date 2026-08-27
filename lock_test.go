package lock

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"
)

func TestLockAcquireNonBlocking(t *testing.T) {
	store := &recordingStore{}
	key := NewKey("resource")
	lock := NewLock(key, store, 0, true)

	acquired, err := lock.Acquire(context.Background(), false)
	if err != nil || !acquired {
		t.Fatalf("Acquire() = (%v, %v), want (true, nil)", acquired, err)
	}
	if got := store.callCount("save"); got != 1 {
		t.Fatalf("Save call count = %d, want 1", got)
	}
}

func TestLockAcquireNonBlockingConflictReturnsFalse(t *testing.T) {
	store := &recordingStore{saveFn: func(*Key) error { return ErrLockConflicted }}
	lock := NewLock(NewKey("resource"), store, 0, true)

	acquired, err := lock.Acquire(context.Background(), false)
	if err != nil || acquired {
		t.Fatalf("Acquire() = (%v, %v), want (false, nil)", acquired, err)
	}
}

func TestLockAcquireWrapsStorageFailure(t *testing.T) {
	cause := errors.New("storage offline")
	store := &recordingStore{saveFn: func(*Key) error { return cause }}
	lock := NewLock(NewKey("resource"), store, 0, true)

	_, err := lock.Acquire(context.Background(), false)
	var acquiringErr *AcquiringError
	if !errors.As(err, &acquiringErr) {
		t.Fatalf("Acquire() error = %T %v, want *AcquiringError", err, err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("Acquire() error does not wrap cause: %v", err)
	}
}

func TestLockBlockingAcquireUsesNativeBlockingStore(t *testing.T) {
	base := &recordingStore{}
	store := &blockingRecordingStore{recordingStore: base}
	lock := NewLock(NewKey("resource"), store, 0, true)

	acquired, err := lock.Acquire(context.Background(), true)
	if err != nil || !acquired {
		t.Fatalf("Acquire(blocking) = (%v, %v), want (true, nil)", acquired, err)
	}
	if base.callCount("wait_and_save") != 1 || base.callCount("save") != 0 {
		t.Fatalf("calls = %+v, want only wait_and_save", base.calls)
	}
}

func TestLockBlockingAcquirePreservesNativeConflict(t *testing.T) {
	base := &recordingStore{}
	store := &blockingRecordingStore{
		recordingStore: base,
		waitAndSaveFn: func(context.Context, *Key) error {
			return ErrLockConflicted
		},
	}
	lock := NewLock(NewKey("resource"), store, 0, true)
	acquired, err := lock.Acquire(context.Background(), true)
	if acquired || !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("Acquire(blocking) = (%v, %v), want (false, ErrLockConflicted)", acquired, err)
	}
}

func TestLockBlockingAcquireRetriesPersistingStoreConflicts(t *testing.T) {
	attempts := 0
	store := &recordingStore{saveFn: func(*Key) error {
		attempts++
		if attempts < 3 {
			return ErrLockConflicted
		}
		return nil
	}}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	lock := NewLock(NewKey("resource"), store, 0, true)

	acquired, err := lock.Acquire(ctx, true)
	if err != nil || !acquired {
		t.Fatalf("Acquire(blocking) = (%v, %v), want (true, nil)", acquired, err)
	}
	if attempts != 3 {
		t.Fatalf("Save attempts = %d, want 3", attempts)
	}
}

func TestLockBlockingAcquireHonorsCancellation(t *testing.T) {
	store := &recordingStore{saveFn: func(*Key) error { return ErrLockConflicted }}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lock := NewLock(NewKey("resource"), store, 0, true)

	_, err := lock.Acquire(ctx, true)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Acquire(blocking) error = %v, want context.Canceled", err)
	}
}

func TestLockAcquireAppliesConfiguredTTL(t *testing.T) {
	store := &recordingStore{}
	key := NewKey("resource")
	lock := NewLock(key, store, 10*time.Second, true)

	acquired, err := lock.Acquire(context.Background(), false)
	if err != nil || !acquired {
		t.Fatalf("Acquire() = (%v, %v)", acquired, err)
	}
	call := store.lastCall("put_off_expiration")
	if call == nil || call.key != key || call.ttl != 10*time.Second {
		t.Fatalf("PutOffExpiration call = %+v, want key and 10s", call)
	}
}

func TestLockAcquireRejectsLockThatExpiredDuringStorage(t *testing.T) {
	key := NewKey("resource")
	store := &recordingStore{
		saveFn: func(key *Key) error {
			key.ReduceLifetime(-time.Nanosecond)
			return nil
		},
	}
	lock := NewLock(key, store, 0, true)

	_, err := lock.Acquire(context.Background(), false)
	if !errors.Is(err, ErrLockExpired) {
		t.Fatalf("Acquire() error = %v, want ErrLockExpired", err)
	}
	if store.callCount("delete") != 1 {
		t.Fatalf("Delete call count = %d, want 1", store.callCount("delete"))
	}
}

func TestLockAcquireResetsAKeyLifetimeFromAnEarlierAttempt(t *testing.T) {
	key := NewKey("resource")
	key.ReduceLifetime(-time.Nanosecond)
	lock := NewLock(key, &recordingStore{}, 0, true)
	acquired, err := lock.Acquire(context.Background(), false)
	if err != nil || !acquired {
		t.Fatalf("Acquire() = (%v, %v), want (true, nil)", acquired, err)
	}
	if key.Expired() {
		t.Fatal("Acquire did not reset the key lifetime")
	}
}

func TestLockRefreshUsesConfiguredOrCustomTTL(t *testing.T) {
	tests := []struct {
		name       string
		configured time.Duration
		requested  time.Duration
		want       time.Duration
	}{
		{"configured", 10 * time.Second, 0, 10 * time.Second},
		{"custom", 10 * time.Second, 20 * time.Second, 20 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &recordingStore{}
			key := NewKey("resource")
			lock := NewLock(key, store, tt.configured, true)
			if err := lock.Refresh(tt.requested); err != nil {
				t.Fatalf("Refresh() error = %v", err)
			}
			call := store.lastCall("put_off_expiration")
			if call == nil || call.ttl != tt.want {
				t.Fatalf("PutOffExpiration call = %+v, want ttl %v", call, tt.want)
			}
		})
	}
}

func TestLockRefreshRequiresTTL(t *testing.T) {
	lock := NewLock(NewKey("resource"), &recordingStore{}, 0, true)
	if err := lock.Refresh(0); !errors.Is(err, ErrInvalidTTL) {
		t.Fatalf("Refresh(0) error = %v, want ErrInvalidTTL", err)
	}
}

func TestLockRefreshConflictIsPreserved(t *testing.T) {
	store := &recordingStore{putOffExpirationFn: func(*Key, time.Duration) error {
		return ErrLockConflicted
	}}
	lock := NewLock(NewKey("resource"), store, time.Second, true)
	if err := lock.Refresh(0); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("Refresh() error = %v, want ErrLockConflicted", err)
	}
}

func TestLockRefreshRejectsLockThatExpiresWhileRefreshing(t *testing.T) {
	store := &recordingStore{putOffExpirationFn: func(key *Key, _ time.Duration) error {
		key.ReduceLifetime(-time.Nanosecond)
		return nil
	}}
	lock := NewLock(NewKey("resource"), store, time.Second, true)
	err := lock.Refresh(0)
	if !errors.Is(err, ErrLockExpired) {
		t.Fatalf("Refresh() error = %v, want ErrLockExpired", err)
	}
	if store.callCount("delete") != 1 {
		t.Fatalf("Delete call count = %d, want 1", store.callCount("delete"))
	}
}

func TestLockRefreshWrapsOtherStorageFailures(t *testing.T) {
	cause := errors.New("storage offline")
	store := &recordingStore{putOffExpirationFn: func(*Key, time.Duration) error { return cause }}
	lock := NewLock(NewKey("resource"), store, time.Second, true)
	err := lock.Refresh(0)
	var acquiringErr *AcquiringError
	if !errors.As(err, &acquiringErr) || !errors.Is(err, cause) {
		t.Fatalf("Refresh() error = %T %v, want wrapping *AcquiringError", err, err)
	}
}

func TestLockIsAcquiredDelegatesToStore(t *testing.T) {
	responses := []bool{true, false}
	store := &recordingStore{existsFn: func(*Key) (bool, error) {
		response := responses[0]
		responses = responses[1:]
		return response, nil
	}}
	lock := NewLock(NewKey("resource"), store, 0, true)

	for _, want := range []bool{true, false} {
		got, err := lock.IsAcquired()
		if err != nil || got != want {
			t.Fatalf("IsAcquired() = (%v, %v), want (%v, nil)", got, err, want)
		}
	}
}

func TestLockReleaseDeletesAndVerifiesOwnershipEnded(t *testing.T) {
	store := &recordingStore{existsFn: func(*Key) (bool, error) { return false, nil }}
	key := NewKey("resource")
	lock := NewLock(key, store, 0, true)
	if err := lock.Release(); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	if store.callCount("delete") != 1 || store.callCount("exists") != 1 {
		t.Fatalf("calls = %+v, want delete then exists", store.calls)
	}
}

func TestLockReleaseWrapsDeleteFailure(t *testing.T) {
	cause := errors.New("delete failed")
	store := &recordingStore{deleteFn: func(*Key) error { return cause }}
	lock := NewLock(NewKey("resource"), store, 0, true)
	err := lock.Release()
	var releasingErr *ReleasingError
	if !errors.As(err, &releasingErr) || !errors.Is(err, cause) {
		t.Fatalf("Release() error = %T %v, want wrapping *ReleasingError", err, err)
	}
	if store.callCount("exists") != 0 {
		t.Fatal("Release checked Exists after Delete failed")
	}
}

func TestLockReleaseFailsIfStoreStillReportsOwnership(t *testing.T) {
	store := &recordingStore{existsFn: func(*Key) (bool, error) { return true, nil }}
	lock := NewLock(NewKey("resource"), store, 0, true)
	err := lock.Release()
	var releasingErr *ReleasingError
	if !errors.As(err, &releasingErr) {
		t.Fatalf("Release() error = %T %v, want *ReleasingError", err, err)
	}
}

func TestLockCloseProvidesDeterministicAutoRelease(t *testing.T) {
	for _, autoRelease := range []bool{true, false} {
		t.Run(fmt.Sprintf("auto_release_%v", autoRelease), func(t *testing.T) {
			owned := true
			store := &recordingStore{
				existsFn: func(*Key) (bool, error) { return owned, nil },
				deleteFn: func(*Key) error { owned = false; return nil },
			}
			lock := NewLock(NewKey("resource"), store, 0, autoRelease)
			if acquired, err := lock.Acquire(context.Background(), false); err != nil || !acquired {
				t.Fatalf("Acquire() = (%v, %v)", acquired, err)
			}
			if err := lock.Close(); err != nil {
				t.Fatalf("Close() error = %v", err)
			}
			wantDeletes := 0
			if autoRelease {
				wantDeletes = 1
			}
			if got := store.callCount("delete"); got != wantDeletes {
				t.Fatalf("Delete call count = %d, want %d", got, wantDeletes)
			}
		})
	}
}

func TestLockLifetimeAccessorsMirrorKey(t *testing.T) {
	key := NewKey("resource")
	lock := NewLock(key, &recordingStore{}, 0, true)
	if lock.Expired() {
		t.Fatal("new lock reported expired")
	}
	if _, ok := lock.RemainingLifetime(); ok {
		t.Fatal("new lock unexpectedly has a remaining lifetime")
	}
	key.ReduceLifetime(-time.Nanosecond)
	if !lock.Expired() {
		t.Fatal("expired key was not reflected by lock")
	}
}

func TestLockAcquireReadUsesSharedStore(t *testing.T) {
	base := &recordingStore{}
	store := &sharedRecordingStore{recordingStore: base}
	lock := NewLock(NewKey("resource"), store, 0, true)
	acquired, err := lock.AcquireRead(context.Background(), false)
	if err != nil || !acquired {
		t.Fatalf("AcquireRead() = (%v, %v)", acquired, err)
	}
	if base.callCount("save_read") != 1 || base.callCount("save") != 0 {
		t.Fatalf("calls = %+v, want only save_read", base.calls)
	}
}

func TestLockAcquireReadConflictReturnsFalse(t *testing.T) {
	base := &recordingStore{}
	store := &sharedRecordingStore{
		recordingStore: base,
		saveReadFn:     func(*Key) error { return ErrLockConflicted },
	}
	lock := NewLock(NewKey("resource"), store, 0, true)
	acquired, err := lock.AcquireRead(context.Background(), false)
	if err != nil || acquired {
		t.Fatalf("AcquireRead() = (%v, %v), want (false, nil)", acquired, err)
	}
}

func TestLockAcquireReadFallsBackToWriteForNonSharedStore(t *testing.T) {
	base := &recordingStore{}
	lock := NewLock(NewKey("resource"), base, 0, true)
	acquired, err := lock.AcquireRead(context.Background(), false)
	if err != nil || !acquired {
		t.Fatalf("AcquireRead() = (%v, %v)", acquired, err)
	}
	if base.callCount("save") != 1 {
		t.Fatalf("Save call count = %d, want 1", base.callCount("save"))
	}
}

func TestLockBlockingAcquireReadUsesNativeBlockingSharedStore(t *testing.T) {
	base := &recordingStore{}
	store := &blockingSharedRecordingStore{recordingStore: base}
	lock := NewLock(NewKey("resource"), store, 0, true)
	acquired, err := lock.AcquireRead(context.Background(), true)
	if err != nil || !acquired {
		t.Fatalf("AcquireRead(blocking) = (%v, %v)", acquired, err)
	}
	if base.callCount("wait_and_save_read") != 1 || base.callCount("save_read") != 0 {
		t.Fatalf("calls = %+v, want only wait_and_save_read", base.calls)
	}
}

func TestLockBlockingAcquireReadRetriesSharedStore(t *testing.T) {
	base := &recordingStore{}
	attempts := 0
	store := &sharedRecordingStore{
		recordingStore: base,
		saveReadFn: func(*Key) error {
			attempts++
			if attempts < 3 {
				return ErrLockConflicted
			}
			return nil
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	lock := NewLock(NewKey("resource"), store, 0, true)
	acquired, err := lock.AcquireRead(ctx, true)
	if err != nil || !acquired || attempts != 3 {
		t.Fatalf("AcquireRead(blocking) = (%v, %v), attempts=%d", acquired, err, attempts)
	}
}

func TestLockLogsSuccessfulAndFailedRelease(t *testing.T) {
	tests := []struct {
		name      string
		store     *recordingStore
		wantLevel slog.Level
		wantMsg   string
		wantErr   bool
	}{
		{
			name:      "success",
			store:     &recordingStore{existsFn: func(*Key) (bool, error) { return false, nil }},
			wantLevel: slog.LevelDebug,
			wantMsg:   "successfully released lock",
		},
		{
			name:      "failure",
			store:     &recordingStore{existsFn: func(*Key) (bool, error) { return true, nil }},
			wantLevel: slog.LevelWarn,
			wantMsg:   "failed to release lock",
			wantErr:   true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := &recordingSlogHandler{}
			logger := slog.New(handler)
			lock := NewLock(NewKey("resource"), tt.store, 0, true)
			lock.SetLogger(logger)
			err := lock.Release()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Release() error = %v, wantErr %v", err, tt.wantErr)
			}
			records := handler.Records()
			if len(records) != 1 || records[0].Level != tt.wantLevel || records[0].Message != tt.wantMsg {
				t.Fatalf("log records = %+v, want one %v %q record", records, tt.wantLevel, tt.wantMsg)
			}
		})
	}
}

func TestNoLockAlwaysSucceedsAndNeverExpires(t *testing.T) {
	var lock NoLock
	if acquired, err := lock.Acquire(context.Background(), false); err != nil || !acquired {
		t.Fatalf("Acquire() = (%v, %v)", acquired, err)
	}
	if acquired, err := lock.AcquireRead(context.Background(), true); err != nil || !acquired {
		t.Fatalf("AcquireRead() = (%v, %v)", acquired, err)
	}
	if err := lock.Refresh(time.Second); err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if acquired, err := lock.IsAcquired(); err != nil || !acquired {
		t.Fatalf("IsAcquired() = (%v, %v)", acquired, err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	if lock.Expired() {
		t.Fatal("NoLock reported expired")
	}
	if _, ok := lock.RemainingLifetime(); ok {
		t.Fatal("NoLock unexpectedly has a lifetime")
	}
}

type recordingSlogHandler struct {
	mu      sync.Mutex
	records []slog.Record
}

func (h *recordingSlogHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordingSlogHandler) Handle(_ context.Context, record slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.records = append(h.records, record.Clone())
	return nil
}

func (h *recordingSlogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *recordingSlogHandler) WithGroup(string) slog.Handler      { return h }

func (h *recordingSlogHandler) Records() []slog.Record {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]slog.Record(nil), h.records...)
}
