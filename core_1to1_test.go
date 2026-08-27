package lock

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"testing"
	"time"
)

func TestKeyTestOneToOne(t *testing.T) {
	t.Run("testSerialize", TestKeyBinaryRoundTripPreservesTransferableStateAndLifetime)
	t.Run("testLegacyPayloadCanBeUnserialized", func(t *testing.T) {
		payload, err := base64.StdEncoding.DecodeString("TzoyNjoiU3ltZm9ueVxDb21wb25lbnRcTG9ja1xLZXkiOjM6e3M6MzY6IgBTeW1mb255XENvbXBvbmVudFxMb2NrXEtleQByZXNvdXJjZSI7czo2OiJsZWdhY3kiO3M6NDA6IgBTeW1mb255XENvbXBvbmVudFxMb2NrXEtleQBleHBpcmluZ1RpbWUiO047czozMzoiAFN5bWZvbnlcQ29tcG9uZW50XExvY2tcS2V5AHN0YXRlIjthOjA6e319")
		if err != nil {
			t.Fatal(err)
		}
		key, err := DecodeKey(payload)
		if err != nil {
			t.Fatalf("DecodeKey() error=%v", err)
		}
		if key.String() != "legacy" {
			t.Fatalf("resource=%q", key.String())
		}
		if _, ok := key.RemainingLifetime(); ok {
			t.Fatal("legacy key unexpectedly expires")
		}
	})
	t.Run("testUnserialize", TestKeyMarkedUnserializableRejectsTransfer)
	t.Run("testUnserializeRejectsStringableTrampoline", func(t *testing.T) {
		payload := []byte(`O:15:"Vendor\Lock\Key":1:{s:8:"resource";O:6:"Gadget":0:{}}`)
		if _, err := DecodeKey(payload); err == nil {
			t.Fatal("DecodeKey accepted object-valued resource payload")
		}
	})
}

func TestLockFactoryTestOneToOne(t *testing.T) {
	t.Run("testCreateLock", TestFactoryCreateUsesIndependentKeysForSameResource)
	t.Run("testCreateLockFromKey", TestFactoryCreateFromKeySharesKeyState)
}

func TestLockTestOneToOne(t *testing.T) {
	t.Run("testAcquireNoBlocking", TestLockAcquireNonBlocking)
	t.Run("testAcquireNoBlockingWithPersistingStoreInterface", TestLockAcquireNonBlocking)
	t.Run("testAcquireBlockingWithPersistingStoreInterface", func(t *testing.T) {
		store := &recordingStore{}
		lock := NewLock(NewKey(t.Name()), store, 0, true)
		acquired, err := lock.Acquire(context.Background(), true)
		if err != nil || !acquired || store.callCount("save") != 1 {
			t.Fatalf("acquired=%v err=%v save_calls=%d", acquired, err, store.callCount("save"))
		}
	})
	t.Run("testAcquireBlockingRetryWithPersistingStoreInterface", TestLockBlockingAcquireRetriesPersistingStoreConflicts)
	t.Run("testAcquireReturnsFalse", TestLockAcquireNonBlockingConflictReturnsFalse)
	t.Run("testAcquireReturnsFalseStoreInterface", TestLockAcquireNonBlockingConflictReturnsFalse)
	t.Run("testAcquireBlockingWithBlockingStoreInterface", TestLockBlockingAcquireUsesNativeBlockingStore)
	t.Run("testAcquireSetsTtl", TestLockAcquireAppliesConfiguredTTL)
	t.Run("testRefresh", func(t *testing.T) { contractTestLockRefresh(t, 10*time.Second, 0, 10*time.Second) })
	t.Run("testRefreshCustom", func(t *testing.T) { contractTestLockRefresh(t, 10*time.Second, 20*time.Second, 20*time.Second) })
	t.Run("testIsAquired", TestLockIsAcquiredDelegatesToStore)
	t.Run("testRelease", TestLockReleaseDeletesAndVerifiesOwnershipEnded)
	t.Run("testReleaseStoreInterface", TestLockReleaseDeletesAndVerifiesOwnershipEnded)
	t.Run("testReleaseOnDestruction", func(t *testing.T) { contractTestLockClose(t, true, 1) })
	t.Run("testNoAutoReleaseWhenNotConfigured", func(t *testing.T) { contractTestLockClose(t, false, 0) })
	t.Run("testReleaseThrowsExceptionWhenDeletionFail", TestLockReleaseWrapsDeleteFailure)
	t.Run("testReleaseThrowsExceptionIfNotWellDeleted", TestLockReleaseFailsIfStoreStillReportsOwnership)
	t.Run("testReleaseThrowsAndLog", func(t *testing.T) { contractTestReleaseLog(t, true) })
	t.Run("testSuccessReleaseLog", func(t *testing.T) { contractTestReleaseLog(t, false) })
	t.Run("testExpiration", func(t *testing.T) { contractTestLockExpirationProvider(t) })
	t.Run("testExpirationStoreInterface", func(t *testing.T) { contractTestLockExpirationProvider(t) })
	t.Run("testAcquireReadNoBlockingWithSharedLockStoreInterface", TestLockAcquireReadUsesSharedStore)
	t.Run("testAcquireReadTwiceWithExpiration", func(t *testing.T) { contractTestAcquireTwiceResetsExpiration(t, true) })
	t.Run("testAcquireTwiceWithExpiration", func(t *testing.T) { contractTestAcquireTwiceResetsExpiration(t, false) })
	t.Run("testAcquireReadBlockingWithBlockingSharedLockStoreInterface", TestLockBlockingAcquireReadUsesNativeBlockingSharedStore)
	t.Run("testAcquireReadBlockingWithSharedLockStoreInterface", TestLockBlockingAcquireReadRetriesSharedStore)
	t.Run("testAcquireReadBlockingWithBlockingLockStoreInterface", func(t *testing.T) {
		base := &recordingStore{}
		store := &blockingRecordingStore{recordingStore: base}
		lock := NewLock(NewKey(t.Name()), store, 0, true)
		acquired, err := lock.AcquireRead(context.Background(), true)
		if err != nil || !acquired {
			t.Fatalf("acquired=%v err=%v", acquired, err)
		}
		if base.callCount("wait_and_save") != 1 {
			t.Fatal("write blocking fallback not used")
		}
	})
	t.Run("testAcquireReadBlockingWithPersistingStoreInterface", func(t *testing.T) {
		attempts := 0
		store := &recordingStore{saveFn: func(*Key) error {
			attempts++
			if attempts < 2 {
				return ErrLockConflicted
			}
			return nil
		}}
		lock := NewLock(NewKey(t.Name()), store, 0, true)
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		acquired, err := lock.AcquireRead(ctx, true)
		if err != nil || !acquired || attempts != 2 {
			t.Fatalf("acquired=%v err=%v attempts=%d", acquired, err, attempts)
		}
	})
}

func contractTestLockRefresh(t *testing.T, configured, requested, want time.Duration) {
	t.Helper()
	store := &recordingStore{}
	key := NewKey(t.Name())
	lock := NewLock(key, store, configured, true)
	if err := lock.Refresh(requested); err != nil {
		t.Fatal(err)
	}
	call := store.lastCall("put_off_expiration")
	if call == nil || call.ttl != want {
		t.Fatalf("call=%+v", call)
	}
}

func contractTestLockClose(t *testing.T, auto bool, wantDelete int) {
	t.Helper()
	owned := true
	store := &recordingStore{existsFn: func(*Key) (bool, error) { return owned, nil }, deleteFn: func(*Key) error { owned = false; return nil }}
	lock := NewLock(NewKey(t.Name()), store, 0, auto)
	if acquired, err := lock.Acquire(context.Background(), false); err != nil || !acquired {
		t.Fatalf("acquired=%v err=%v", acquired, err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if store.callCount("delete") != wantDelete {
		t.Fatalf("delete calls=%d", store.callCount("delete"))
	}
}

func contractTestReleaseLog(t *testing.T, fail bool) {
	t.Helper()
	handler := &recordingSlogHandler{}
	store := &recordingStore{existsFn: func(*Key) (bool, error) { return fail, nil }}
	lock := NewLock(NewKey(t.Name()), store, 0, true)
	lock.SetLogger(slog.New(handler))
	err := lock.Release()
	if fail && !errors.As(err, new(*ReleasingError)) {
		t.Fatalf("error=%v", err)
	}
	if !fail && err != nil {
		t.Fatal(err)
	}
	if len(handler.Records()) != 1 {
		t.Fatalf("records=%v", handler.Records())
	}
}

func contractTestLockExpirationProvider(t *testing.T) {
	t.Helper()
	cases := []struct {
		name    string
		ttls    []time.Duration
		resetAt int
		want    bool
	}{
		{"minus_point_one", []time.Duration{-100 * time.Millisecond}, -1, true},
		{"positive_then_negative", []time.Duration{100 * time.Millisecond, -100 * time.Millisecond}, -1, true},
		{"negative_then_positive", []time.Duration{-100 * time.Millisecond, 100 * time.Millisecond}, -1, true},
		{"empty", nil, -1, false},
		{"positive", []time.Duration{100 * time.Millisecond}, -1, false},
		{"negative_then_reset", []time.Duration{-100 * time.Millisecond}, 1, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			key := NewKey(t.Name())
			lock := NewLock(key, &recordingStore{}, 10*time.Second, true)
			for i, ttl := range tc.ttls {
				key.ReduceLifetime(ttl)
				if tc.resetAt == i+1 {
					key.ResetLifetime()
				}
			}
			if got := lock.Expired(); got != tc.want {
				t.Fatalf("Expired=%v want=%v", got, tc.want)
			}
		})
	}
}

func contractTestAcquireTwiceResetsExpiration(t *testing.T, read bool) {
	t.Helper()
	key := NewKey(t.Name())
	store := &recordingStore{
		existsFn: func(*Key) (bool, error) { return false, nil },
		putOffExpirationFn: func(key *Key, ttl time.Duration) error {
			key.ReduceLifetime(ttl)
			return nil
		},
	}
	lock := NewLock(key, store, 20*time.Millisecond, true)
	acquire := func() (bool, error) {
		if read {
			return lock.AcquireRead(context.Background(), false)
		}
		return lock.Acquire(context.Background(), false)
	}
	if got, err := acquire(); err != nil || !got {
		t.Fatalf("first=%v err=%v", got, err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	<-time.After(30 * time.Millisecond)
	if got, err := acquire(); err != nil || !got {
		t.Fatalf("second=%v err=%v", got, err)
	}
}
