package lock

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMysqlStoreTestOneToOne(t *testing.T) {
	t.Run("testDriverRequirement", func(t *testing.T) {
		if _, err := NewMySQLStore(newMemoryLeaseBackend(), MySQLStoreOptions{Driver: "sqlite"}); err == nil {
			t.Fatal("expected invalid driver")
		}
	})
	t.Run("testExceptionModeRequirement", func(t *testing.T) {
		if _, err := NewMySQLStore(newMemoryLeaseBackend(), MySQLStoreOptions{Driver: "mysql", ErrorMode: SQLErrorModeSilent}); err == nil {
			t.Fatal("expected invalid error mode")
		}
	})
	for _, name := range []string{"testOtherConnConflictException", "testExistsOnKeyClone", "testDeleteKeyWhileNotOwned", "testStoresAreStateless", "testDsnConstructor", "testStringifiedFetches", "testNativePreparedStatements", "testPutOffExpirationWhenLockIsLost", "testDeleteReleasesTheResourceWhenLockIsLost", "testResourcesDifferingOnlyByCase"} {
		name := name
		t.Run(name, func(t *testing.T) { runMySQLSpecificScenario(t, name, false) })
	}
}

func TestDoctrineDbalMysqlStoreTestOneToOne(t *testing.T) {
	t.Run("testInvalidDriver", func(t *testing.T) {
		for _, source := range []string{"sqlite_dsn", "sqlite_connection"} {
			t.Run(source, func(t *testing.T) {
				if _, err := NewMySQLStore(newMemoryLeaseBackend(), MySQLStoreOptions{Driver: "sqlite"}); err == nil {
					t.Fatal("expected invalid driver")
				}
			})
		}
	})
	t.Run("testSupportedPlatforms", func(t *testing.T) {
		for _, version := range []string{"8.0.0", "10.6.0-MariaDB"} {
			t.Run(version, func(t *testing.T) {
				if _, err := NewMySQLStore(newMemoryLeaseBackend(), MySQLStoreOptions{Driver: "mysql", ServerVersion: version}); err != nil {
					t.Fatal(err)
				}
			})
		}
	})
	t.Run("testSaveAfterConflict", func(t *testing.T) { contractAdvisorySaveAfterConflict(t, true) })
	t.Run("testWaitAndSaveAfterConflictReleasesLockFromInternalStore", func(t *testing.T) {
		backend := newMemoryLeaseBackend()
		owner := newMySQLStoreWithBackend(t, backend)
		waiter := newMySQLStoreWithBackend(t, backend)
		contractBlockingWaitAfterCanceledAttempt(t, owner, waiter)
	})
	for _, name := range []string{"testOtherConnConflictException", "testExistsOnKeyClone", "testDeleteKeyWhileNotOwned", "testStoresAreStateless", "testDsnConstructor", "testStringifiedFetches", "testNativePreparedStatements", "testPutOffExpirationWhenLockIsLost", "testDeleteReleasesTheResourceWhenLockIsLost", "testResourcesDifferingOnlyByCase"} {
		name := name
		t.Run(name, func(t *testing.T) { runMySQLSpecificScenario(t, name, true) })
	}
}

func runMySQLSpecificScenario(t *testing.T, name string, dbal bool) {
	t.Helper()
	backend := newMemoryLeaseBackend()
	newStore := func(options MySQLStoreOptions) Store {
		if options.Driver == "" {
			options.Driver = "mysql"
		}
		store, err := NewMySQLStore(backend, options)
		return mustStore(t, store, err)
	}
	switch name {
	case "testOtherConnConflictException":
		first, second := newStore(MySQLStoreOptions{}), newStore(MySQLStoreOptions{})
		if err := first.Save(NewKey("foo")); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, second, NewKey("foo"), false)
		err := second.Save(NewKey("foo"))
		if !errors.Is(err, ErrLockConflicted) || !strings.Contains(err.Error(), "acquired by other") {
			t.Fatalf("error=%v", err)
		}
	case "testExistsOnKeyClone":
		store, key := newStore(MySQLStoreOptions{}), NewKey("foo")
		if err := store.Save(key); err != nil {
			t.Fatal(err)
		}
		data, err := NormalizeKey(key)
		if err != nil {
			t.Fatal(err)
		}
		clone, err := DenormalizeKey(data)
		if err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, key, true)
		assertStoreExists(t, store, clone, true)
	case "testDeleteKeyWhileNotOwned":
		store := newStore(MySQLStoreOptions{})
		owner, other := NewKey("foo"), NewKey("foo")
		if err := store.Save(owner); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(other); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("error=%v", err)
		}
		if err := store.Delete(other); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, owner, true)
		assertStoreExists(t, store, other, false)
	case "testStoresAreStateless":
		first, second := newStore(MySQLStoreOptions{}), newStore(MySQLStoreOptions{})
		key := NewKey("foo")
		if err := first.Save(key); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, first, key, true)
		assertStoreExists(t, second, key, true)
		if err := second.Delete(key); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, first, key, false)
		assertStoreExists(t, second, key, false)
	case "testDsnConstructor":
		dsn := "mysql:host=localhost;dbname=test;"
		if dbal {
			dsn = "mysql+advisory://user:pass@localhost"
		}
		config, err := ParseMySQLStoreDSN(dsn)
		if err != nil {
			t.Fatal(err)
		}
		store, err := NewMySQLStore(backend, config)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Save(NewKey("foo")); err != nil {
			t.Fatal(err)
		}
	case "testStringifiedFetches":
		store := newStore(MySQLStoreOptions{StringifyResults: true})
		contractSaveExistsDelete(t, store)
	case "testNativePreparedStatements":
		store := newStore(MySQLStoreOptions{NativePreparedStatements: true})
		contractSaveExistsDelete(t, store)
	case "testPutOffExpirationWhenLockIsLost":
		store, key := newStore(MySQLStoreOptions{}), NewKey("foo")
		if err := store.Save(key); err != nil {
			t.Fatal(err)
		}
		backend.ForceRelease("foo")
		if err := store.PutOffExpiration(key, 300*time.Second); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("error=%v", err)
		}
	case "testDeleteReleasesTheResourceWhenLockIsLost":
		store, key := newStore(MySQLStoreOptions{}), NewKey("foo")
		if err := store.Save(key); err != nil {
			t.Fatal(err)
		}
		backend.ForceRelease("foo")
		if err := store.Delete(key); err != nil {
			t.Fatal(err)
		}
		replacement := NewKey("foo")
		if err := store.Save(replacement); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, replacement, true)
	case "testResourcesDifferingOnlyByCase":
		store := newStore(MySQLStoreOptions{})
		lower, upper := NewKey("foo"), NewKey("FOO")
		if err := store.Save(lower); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(upper); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, upper, true)
		if err := store.Delete(upper); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, upper, false)
		assertStoreExists(t, store, lower, true)
		other := newStore(MySQLStoreOptions{})
		if err := other.Save(NewKey("foo")); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("error=%v", err)
		}
	}
}

func contractSaveExistsDelete(t *testing.T, store Store) {
	t.Helper()
	key := NewKey("foo")
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, key, true)
	if err := store.Delete(key); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, key, false)
}

func newMySQLStoreWithBackend(t *testing.T, backend *memoryLeaseBackend) Store {
	t.Helper()
	store, err := NewMySQLStore(backend, MySQLStoreOptions{})
	return mustStore(t, store, err)
}

func contractBlockingWaitAfterCanceledAttempt(t *testing.T, ownerStore, waiterStore Store) {
	t.Helper()
	owner := NewKey(t.Name())
	if err := ownerStore.Save(owner); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	waiter := NewKey(t.Name())
	if err := waiterStore.(BlockingStore).WaitAndSave(ctx, waiter); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
	if err := ownerStore.Delete(owner); err != nil {
		t.Fatal(err)
	}
	if err := waiterStore.(BlockingStore).WaitAndSave(context.Background(), waiter); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, waiterStore, waiter, true)
}
