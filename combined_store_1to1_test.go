package lock

import (
	"errors"
	"testing"
	"time"
)

func TestCombinedStoreTestOneToOne(t *testing.T) {
	t.Run("testSaveThrowsExceptionOnFailure", func(t *testing.T) {
		store, _, _ := newFailingCombinedStore(t)
		if err := store.Save(NewKey(t.Name())); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("testSaveCleanupOnFailure", func(t *testing.T) {
		store, first, second := newFailingCombinedStore(t)
		_ = store.Save(NewKey(t.Name()))
		if first.callCount("delete") != 1 || second.callCount("delete") != 1 {
			t.Fatalf("delete calls=%d,%d", first.callCount("delete"), second.callCount("delete"))
		}
	})
	t.Run("testSaveAbortWhenStrategyCantBeMet", func(t *testing.T) {
		first := &recordingStore{saveFn: func(*Key) error { return ErrLockConflicted }}
		second := &recordingStore{}
		strategy := strategyStub{isMetFn: func(int, int) bool { return false }, canBeMetFn: func(int, int) bool { return false }}
		store, err := NewCombinedStore([]Store{first, second}, strategy)
		if err != nil {
			t.Fatal(err)
		}
		_ = store.Save(NewKey(t.Name()))
		if second.callCount("save") != 0 {
			t.Fatal("queried store after quorum became impossible")
		}
	})
	t.Run("testputOffExpirationThrowsExceptionOnFailure", func(t *testing.T) {
		store, _, _ := newFailingExpirationCombinedStore(t)
		if err := store.PutOffExpiration(NewKey(t.Name()), time.Second); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("testputOffExpirationCleanupOnFailure", func(t *testing.T) {
		store, first, second := newFailingExpirationCombinedStore(t)
		_ = store.PutOffExpiration(NewKey(t.Name()), time.Second)
		if first.callCount("delete") != 1 || second.callCount("delete") != 1 {
			t.Fatalf("delete calls=%d,%d", first.callCount("delete"), second.callCount("delete"))
		}
	})
	t.Run("testputOffExpirationAbortWhenStrategyCantBeMet", func(t *testing.T) {
		first := &recordingStore{putOffExpirationFn: func(*Key, time.Duration) error { return ErrLockConflicted }}
		second := &recordingStore{}
		strategy := strategyStub{isMetFn: func(int, int) bool { return false }, canBeMetFn: func(int, int) bool { return false }}
		store, err := NewCombinedStore([]Store{first, second}, strategy)
		if err != nil {
			t.Fatal(err)
		}
		_ = store.PutOffExpiration(NewKey(t.Name()), time.Second)
		if second.callCount("put_off_expiration") != 0 {
			t.Fatal("refreshed store after quorum became impossible")
		}
	})
	t.Run("testPutOffExpirationIgnoreNonExpiringStorage", func(t *testing.T) {
		first, second := &recordingStore{}, &recordingStore{}
		store, err := NewCombinedStore([]Store{first, second}, UnanimousStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.PutOffExpiration(NewKey(t.Name()), time.Second); err != nil {
			t.Fatal(err)
		}
		if first.callCount("put_off_expiration") != 1 || second.callCount("put_off_expiration") != 1 {
			t.Fatal("not all stores refreshed")
		}
	})
	t.Run("testExistsDontAskToEveryBody", func(t *testing.T) {
		first := &recordingStore{existsFn: func(*Key) (bool, error) { return false, nil }}
		second := &recordingStore{}
		strategy := strategyStub{isMetFn: func(int, int) bool { return true }, canBeMetFn: func(int, int) bool { return true }}
		store, _ := NewCombinedStore([]Store{first, second}, strategy)
		got, err := store.Exists(NewKey(t.Name()))
		if err != nil || !got {
			t.Fatalf("got=%v err=%v", got, err)
		}
		if second.callCount("exists") != 0 {
			t.Fatal("queried unnecessary store")
		}
	})
	t.Run("testExistsAbortWhenStrategyCantBeMet", func(t *testing.T) {
		first, second := &recordingStore{}, &recordingStore{}
		strategy := strategyStub{isMetFn: func(int, int) bool { return false }, canBeMetFn: func(int, int) bool { return false }}
		store, _ := NewCombinedStore([]Store{first, second}, strategy)
		got, err := store.Exists(NewKey(t.Name()))
		if err != nil || got {
			t.Fatalf("got=%v err=%v", got, err)
		}
		if second.callCount("exists") != 0 {
			t.Fatal("queried store after impossible quorum")
		}
	})
	t.Run("testDeleteDontStopOnFailure", func(t *testing.T) {
		first := &recordingStore{deleteFn: func(*Key) error { return errors.New("boom") }}
		second := &recordingStore{}
		store, _ := NewCombinedStore([]Store{first, second}, UnanimousStrategy{})
		if err := store.Delete(NewKey(t.Name())); err != nil {
			t.Fatal(err)
		}
		if second.callCount("delete") != 1 {
			t.Fatal("delete stopped")
		}
	})
	t.Run("testExistsDontStopOnFailure", func(t *testing.T) {
		first := &recordingStore{existsFn: func(*Key) (bool, error) { return false, errors.New("boom") }}
		second := &recordingStore{existsFn: func(*Key) (bool, error) { return false, nil }}
		strategy := strategyStub{isMetFn: func(int, int) bool { return false }, canBeMetFn: func(int, int) bool { return true }}
		store, _ := NewCombinedStore([]Store{first, second}, strategy)
		got, err := store.Exists(NewKey(t.Name()))
		if err != nil || got {
			t.Fatalf("got=%v err=%v", got, err)
		}
		if second.callCount("exists") != 1 {
			t.Fatal("exists stopped")
		}
	})
	t.Run("testSaveReadWithCompatibleStore", func(t *testing.T) {
		base := &recordingStore{}
		shared := &sharedRecordingStore{recordingStore: base}
		store, err := NewCombinedStore([]Store{shared}, UnanimousStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRead(NewKey(t.Name())); err != nil {
			t.Fatal(err)
		}
		if base.callCount("save_read") != 1 {
			t.Fatal("SaveRead not used")
		}
	})
}

func newFailingCombinedStore(t *testing.T) (*CombinedStore, *recordingStore, *recordingStore) {
	t.Helper()
	first := &recordingStore{saveFn: func(*Key) error { return ErrLockConflicted }}
	second := &recordingStore{saveFn: func(*Key) error { return ErrLockConflicted }}
	strategy := strategyStub{isMetFn: func(int, int) bool { return false }, canBeMetFn: func(int, int) bool { return true }}
	store, err := NewCombinedStore([]Store{first, second}, strategy)
	if err != nil {
		t.Fatal(err)
	}
	return store, first, second
}

func newFailingExpirationCombinedStore(t *testing.T) (*CombinedStore, *recordingStore, *recordingStore) {
	t.Helper()
	fail := func(*Key, time.Duration) error { return ErrLockConflicted }
	first := &recordingStore{putOffExpirationFn: fail}
	second := &recordingStore{putOffExpirationFn: fail}
	strategy := strategyStub{isMetFn: func(int, int) bool { return false }, canBeMetFn: func(int, int) bool { return true }}
	store, err := NewCombinedStore([]Store{first, second}, strategy)
	if err != nil {
		t.Fatal(err)
	}
	return store, first, second
}
