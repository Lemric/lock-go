package lock

import (
	"errors"
	"testing"
	"time"
)

func TestCombinedStoreRequiresStoresAndStrategy(t *testing.T) {
	if _, err := NewCombinedStore(nil, UnanimousStrategy{}); err == nil {
		t.Fatal("NewCombinedStore accepted no stores")
	}
	if _, err := NewCombinedStore([]Store{nil}, UnanimousStrategy{}); err == nil {
		t.Fatal("NewCombinedStore accepted a nil store")
	}
	if _, err := NewCombinedStore([]Store{&recordingStore{}}, nil); err == nil {
		t.Fatal("NewCombinedStore accepted a nil strategy")
	}
}

func TestCombinedStoreImplementsTheRegularAndSharedStoreContracts(t *testing.T) {
	newCombined := func(t *testing.T) *CombinedStore {
		t.Helper()
		store, err := NewCombinedStore(
			[]Store{NewInMemoryStore(), NewInMemoryStore()},
			UnanimousStrategy{},
		)
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	runStoreContract(t, func(t *testing.T) Store { return newCombined(t) })
	runSharedStoreContract(t, newCombined(t))
}

func TestCombinedStoreSaveSucceedsWhenStrategyIsMet(t *testing.T) {
	first := &recordingStore{}
	second := &recordingStore{saveFn: func(*Key) error { return errors.New("offline") }}
	third := &recordingStore{}
	store, err := NewCombinedStore([]Store{first, second, third}, ConsensusStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(NewKey("resource")); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if first.callCount("save") != 1 || second.callCount("save") != 1 || third.callCount("save") != 1 {
		t.Fatal("combined store did not ask all stores needed to meet consensus")
	}
}

func TestCombinedStoreSaveFailureCleansEveryStoreAndReturnsConflict(t *testing.T) {
	first := &recordingStore{}
	second := &recordingStore{saveFn: func(*Key) error { return errors.New("offline") }}
	store, err := NewCombinedStore([]Store{first, second}, UnanimousStrategy{})
	if err != nil {
		t.Fatal(err)
	}

	err = store.Save(NewKey("resource"))
	if !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("Save() error = %v, want ErrLockConflicted", err)
	}
	if first.callCount("delete") != 1 || second.callCount("delete") != 1 {
		t.Fatalf("cleanup calls: first=%d second=%d, want 1 each", first.callCount("delete"), second.callCount("delete"))
	}
}

func TestCombinedStoreSaveStopsWhenStrategyCannotBeMet(t *testing.T) {
	first := &recordingStore{saveFn: func(*Key) error { return ErrLockConflicted }}
	second := &recordingStore{}
	strategy := strategyStub{
		isMetFn:    func(int, int) bool { return false },
		canBeMetFn: func(failures, _ int) bool { return failures == 0 },
	}
	store, err := NewCombinedStore([]Store{first, second}, strategy)
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Save(NewKey("resource"))
	if second.callCount("save") != 0 {
		t.Fatalf("second Save call count = %d, want 0", second.callCount("save"))
	}
}

func TestCombinedStoreSaveRejectsKeyThatExpiresDuringFanout(t *testing.T) {
	first := &recordingStore{saveFn: func(key *Key) error {
		key.ReduceLifetime(-time.Nanosecond)
		return nil
	}}
	store, err := NewCombinedStore([]Store{first}, UnanimousStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(NewKey("resource")); !errors.Is(err, ErrLockExpired) {
		t.Fatalf("Save() error = %v, want ErrLockExpired", err)
	}
}

func TestCombinedStoreSaveReadUsesSharedCapabilityOrFallsBackToWrite(t *testing.T) {
	sharedBase := &recordingStore{}
	shared := &sharedRecordingStore{recordingStore: sharedBase}
	plain := &recordingStore{}
	store, err := NewCombinedStore([]Store{shared, plain}, UnanimousStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(NewKey("resource")); err != nil {
		t.Fatalf("SaveRead() error = %v", err)
	}
	if sharedBase.callCount("save_read") != 1 || sharedBase.callCount("save") != 0 {
		t.Fatalf("shared calls = %+v, want SaveRead", sharedBase.calls)
	}
	if plain.callCount("save") != 1 {
		t.Fatalf("plain Save call count = %d, want 1", plain.callCount("save"))
	}
}

func TestCombinedStorePutOffExpirationAdjustsTTLAndRequiresQuorum(t *testing.T) {
	first := &recordingStore{}
	second := &recordingStore{}
	store, err := NewCombinedStore([]Store{first, second}, UnanimousStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	ttl := time.Minute
	if err := store.PutOffExpiration(NewKey("resource"), ttl); err != nil {
		t.Fatalf("PutOffExpiration() error = %v", err)
	}
	for i, child := range []*recordingStore{first, second} {
		call := child.lastCall("put_off_expiration")
		if call == nil || call.ttl <= 0 || call.ttl > ttl {
			t.Fatalf("store %d ttl call = %+v, want 0 < ttl <= %v", i, call, ttl)
		}
	}
}

func TestCombinedStorePutOffExpirationFailureCleansAllStores(t *testing.T) {
	fail := func(*Key, time.Duration) error { return ErrLockConflicted }
	first := &recordingStore{putOffExpirationFn: fail}
	second := &recordingStore{putOffExpirationFn: fail}
	store, err := NewCombinedStore([]Store{first, second}, UnanimousStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	err = store.PutOffExpiration(NewKey("resource"), time.Second)
	if !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("PutOffExpiration() error = %v, want ErrLockConflicted", err)
	}
	if first.callCount("delete") != 1 || second.callCount("delete") != 1 {
		t.Fatal("failed refresh did not clean every store")
	}
}

func TestCombinedStoreExistsShortCircuitsWhenOutcomeIsKnown(t *testing.T) {
	t.Run("quorum_met", func(t *testing.T) {
		first := &recordingStore{existsFn: func(*Key) (bool, error) { return true, nil }}
		second := &recordingStore{existsFn: func(*Key) (bool, error) { t.Fatal("second store must not be queried"); return false, nil }}
		strategy := strategyStub{
			isMetFn:    func(successes, _ int) bool { return successes == 1 },
			canBeMetFn: func(int, int) bool { return true },
		}
		store, _ := NewCombinedStore([]Store{first, second}, strategy)
		got, err := store.Exists(NewKey("resource"))
		if err != nil || !got {
			t.Fatalf("Exists() = (%v, %v), want (true, nil)", got, err)
		}
	})

	t.Run("quorum_impossible", func(t *testing.T) {
		first := &recordingStore{existsFn: func(*Key) (bool, error) { return false, nil }}
		second := &recordingStore{existsFn: func(*Key) (bool, error) { t.Fatal("second store must not be queried"); return true, nil }}
		strategy := strategyStub{
			isMetFn:    func(int, int) bool { return false },
			canBeMetFn: func(failures, _ int) bool { return failures == 0 },
		}
		store, _ := NewCombinedStore([]Store{first, second}, strategy)
		got, err := store.Exists(NewKey("resource"))
		if err != nil || got {
			t.Fatalf("Exists() = (%v, %v), want (false, nil)", got, err)
		}
	})
}

func TestCombinedStoreExistsTreatsChildErrorAsFailureAndContinues(t *testing.T) {
	first := &recordingStore{existsFn: func(*Key) (bool, error) { return false, errors.New("offline") }}
	second := &recordingStore{existsFn: func(*Key) (bool, error) { return true, nil }}
	store, err := NewCombinedStore([]Store{first, second}, ConsensusStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.Exists(NewKey("resource"))
	if err != nil {
		t.Fatalf("Exists() error = %v", err)
	}
	if got {
		t.Fatal("one success out of two unexpectedly met consensus")
	}
	if second.callCount("exists") != 1 {
		t.Fatal("Exists stopped after a child error while quorum was still possible")
	}
}

func TestCombinedStoreDeleteContinuesAfterChildFailure(t *testing.T) {
	first := &recordingStore{deleteFn: func(*Key) error { return errors.New("offline") }}
	second := &recordingStore{}
	store, err := NewCombinedStore([]Store{first, second}, UnanimousStrategy{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(NewKey("resource")); err != nil {
		t.Fatalf("Delete() error = %v, want child failures swallowed", err)
	}
	if second.callCount("delete") != 1 {
		t.Fatal("Delete did not continue to the second store")
	}
}
