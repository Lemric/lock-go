package lock

import (
	"context"
	"errors"
	"testing"
	"time"
)

type storeContractSuite struct {
	name string
	new  func(*testing.T) Store
}

func allStoreContractSuites() []storeContractSuite {
	return []storeContractSuite{
		{"CombinedStoreTest", func(t *testing.T) Store {
			store, err := NewCombinedStore([]Store{NewInMemoryStore()}, UnanimousStrategy{})
			return mustStore(t, store, err)
		}},
		{"DoctrineDbalMysqlStoreTest", func(t *testing.T) Store { return newMySQLStoreForTest(t) }},
		{"DoctrineDbalPostgreSqlStoreTest", func(t *testing.T) Store { return newPostgreSQLStoreForTest(t) }},
		{"DoctrineDbalStoreTest", func(t *testing.T) Store { return newSQLStoreForTest(t, "sqlite") }},
		{"FlockStoreTest", func(t *testing.T) Store {
			store, err := NewFileStore(t.TempDir())
			return mustStore(t, store, err)
		}},
		{"InMemoryStoreTest", func(*testing.T) Store { return NewInMemoryStore() }},
		{"MemcachedStoreTest", func(t *testing.T) Store { return newMemcachedStoreForTest(t) }},
		{"MongoDbStoreTest", func(t *testing.T) Store { return newMongoDBStoreForTest(t) }},
		{"MysqlStoreTest", func(t *testing.T) Store { return newMySQLStoreForTest(t) }},
		{"PdoStoreTest", func(t *testing.T) Store { return newSQLStoreForTest(t, "sqlite") }},
		{"PostgreSqlStoreTest", func(t *testing.T) Store { return newPostgreSQLStoreForTest(t) }},
		{"PredisStoreWithExceptionsTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"PredisStoreWithoutExceptionsTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RedisArrayStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RedisClusterStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RedisStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RelayClusterStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RelayStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"SemaphoreStoreTest", func(t *testing.T) Store {
			store, err := NewSemaphoreStore("", newMemoryLeaseBackend())
			return mustStore(t, store, err)
		}},
		{"ZookeeperStoreTest", func(t *testing.T) Store {
			store, err := NewZooKeeperStore(newMemoryLeaseBackend(), "/")
			return mustStore(t, store, err)
		}},
	}
}

func TestAbstractStoreTestCaseOneToOne(t *testing.T) {
	for _, suite := range allStoreContractSuites() {
		t.Run(suite.name, func(t *testing.T) {
			t.Run("testSave", func(t *testing.T) { contractTestStoreSave(t, suite.new(t)) })
			t.Run("testSaveWithDifferentResources", func(t *testing.T) { contractTestStoreDifferentResources(t, suite.new(t)) })
			t.Run("testSaveWithDifferentKeysOnSameResources", func(t *testing.T) { contractTestStoreSameResourceConflict(t, suite.new(t)) })
			t.Run("testSaveTwice", func(t *testing.T) { contractTestStoreSaveTwice(t, suite.new(t)) })
			t.Run("testDeleteIsolated", func(t *testing.T) { contractTestStoreDeleteIsolated(t, suite.new(t)) })
		})
	}
}

func TestSharedLockStoreTestTraitOneToOne(t *testing.T) {
	suites := []storeContractSuite{
		{"CombinedStoreTest", allStoreContractSuites()[0].new},
		{"DoctrineDbalPostgreSqlStoreTest", func(t *testing.T) Store { return newPostgreSQLStoreForTest(t) }},
		{"FlockStoreTest", func(t *testing.T) Store { store, err := NewFileStore(t.TempDir()); return mustStore(t, store, err) }},
		{"InMemoryStoreTest", func(*testing.T) Store { return NewInMemoryStore() }},
		{"PostgreSqlStoreTest", func(t *testing.T) Store { return newPostgreSQLStoreForTest(t) }},
		{"RedisStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RelayStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
	}
	for _, suite := range suites {
		t.Run(suite.name, func(t *testing.T) {
			t.Run("testSharedLockReadFirst", func(t *testing.T) { contractTestSharedReadFirst(t, suite.new(t).(SharedStore)) })
			t.Run("testSharedLockWriteFirst", func(t *testing.T) { contractTestSharedWriteFirst(t, suite.new(t).(SharedStore)) })
			t.Run("testSharedLockReleaseReadLockFirstWriteSecondReadThird", func(t *testing.T) { contractTestSharedReleaseSequence(t, suite.new(t).(SharedStore)) })
			t.Run("testSharedLockPromote", func(t *testing.T) { contractTestSharedPromotionConflict(t, suite.new(t).(SharedStore)) })
			t.Run("testSharedLockPromoteAllowed", func(t *testing.T) { contractTestSharedPromotionAllowed(t, suite.new(t).(SharedStore)) })
			t.Run("testSharedLockDemote", func(t *testing.T) { contractTestSharedDemotion(t, suite.new(t).(SharedStore)) })
		})
	}
}

func TestExpiringStoreTestTraitOneToOne(t *testing.T) {
	suites := []storeContractSuite{
		{"CombinedStoreTest", func(t *testing.T) Store {
			store, err := NewCombinedStore([]Store{newRedisStoreForTest(t)}, UnanimousStrategy{})
			return mustStore(t, store, err)
		}},
		{"DoctrineDbalStoreTest", func(t *testing.T) Store { return newSQLStoreForTest(t, "sqlite") }},
		{"MemcachedStoreTest", func(t *testing.T) Store { return newMemcachedStoreForTest(t) }},
		{"MongoDbStoreTest", func(t *testing.T) Store { return newMongoDBStoreForTest(t) }},
		{"PdoStoreTest", func(t *testing.T) Store { return newSQLStoreForTest(t, "sqlite") }},
		{"PredisStoreWithExceptionsTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"PredisStoreWithoutExceptionsTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RedisArrayStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RedisClusterStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RedisStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RelayClusterStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
		{"RelayStoreTest", func(t *testing.T) Store { return newRedisStoreForTest(t) }},
	}
	for _, suite := range suites {
		t.Run(suite.name, func(t *testing.T) {
			ttl, wait := 40*time.Millisecond, 60*time.Millisecond
			minimumSecondTTL := suite.name == "DoctrineDbalStoreTest" || suite.name == "MemcachedStoreTest" || suite.name == "PdoStoreTest"
			if minimumSecondTTL {
				ttl, wait = time.Second, 1100*time.Millisecond
			}
			t.Run("testExpiration", func(t *testing.T) { contractTestExpiration(t, suite.new(t), ttl, wait) })
			if !minimumSecondTTL {
				t.Run("testAbortAfterExpiration", func(t *testing.T) { contractTestAbortAfterExpiration(t, suite.new(t)) })
			}
			t.Run("testRefreshLock", func(t *testing.T) { contractTestExpiration(t, suite.new(t), ttl, wait) })
			t.Run("testSetExpiration", func(t *testing.T) { contractTestSetExpiration(t, suite.new(t)) })
			t.Run("testExpiredLockCleaned", func(t *testing.T) { contractTestExpiredLockCleaned(t, suite.new(t)) })
		})
	}
}

func TestBlockingStoreTestTraitOneToOne(t *testing.T) {
	suites := []storeContractSuite{
		{"DoctrineDbalMysqlStoreTest", func(t *testing.T) Store { return newMySQLStoreForTest(t) }},
		{"DoctrineDbalPostgreSqlStoreTest", func(t *testing.T) Store { return newPostgreSQLStoreForTest(t) }},
		{"FlockStoreTest", func(t *testing.T) Store { store, err := NewFileStore(t.TempDir()); return mustStore(t, store, err) }},
		{"MysqlStoreTest", func(t *testing.T) Store { return newMySQLStoreForTest(t) }},
		{"PostgreSqlStoreTest", func(t *testing.T) Store { return newPostgreSQLStoreForTest(t) }},
		{"SemaphoreStoreTest", func(t *testing.T) Store {
			store, err := NewSemaphoreStore("", newMemoryLeaseBackend())
			return mustStore(t, store, err)
		}},
	}
	for _, suite := range suites {
		t.Run(suite.name+"/testBlockingLocks", func(t *testing.T) {
			contractTestBlockingLocks(t, suite.new(t).(BlockingStore))
		})
	}
}

func TestUnserializableTestTraitOneToOne(t *testing.T) {
	suites := []storeContractSuite{
		{"FlockStoreTest", func(t *testing.T) Store { store, err := NewFileStore(t.TempDir()); return mustStore(t, store, err) }},
		{"SemaphoreStoreTest", func(t *testing.T) Store {
			store, err := NewSemaphoreStore("", newMemoryLeaseBackend())
			return mustStore(t, store, err)
		}},
		{"ZookeeperStoreTest", func(t *testing.T) Store {
			store, err := NewZooKeeperStore(newMemoryLeaseBackend(), "/")
			return mustStore(t, store, err)
		}},
	}
	for _, suite := range suites {
		t.Run(suite.name+"/testUnserializableKey", func(t *testing.T) {
			key := NewKey(t.Name())
			store := suite.new(t)
			if err := store.Save(key); err != nil {
				t.Fatal(err)
			}
			if _, err := key.MarshalBinary(); !errors.Is(err, ErrUnserializableKey) {
				t.Fatalf("MarshalBinary() error = %v, want ErrUnserializableKey", err)
			}
		})
	}
}

func mustStore[T Store](t *testing.T, store T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatalf("construct store: %v", err)
	}
	return store
}

func newRedisStoreForTest(t *testing.T) Store {
	t.Helper()
	store, err := NewRedisStore(newMemoryLeaseBackend(), 5*time.Second)
	return mustStore(t, store, err)
}

func newMemcachedStoreForTest(t *testing.T) Store {
	t.Helper()
	store, err := NewMemcachedStore(newMemoryLeaseBackend(), 5*time.Second)
	return mustStore(t, store, err)
}

func newMongoDBStoreForTest(t *testing.T) Store {
	t.Helper()
	store, err := NewMongoDBStore(newMemoryLeaseBackend(), MongoDBOptions{Database: "test", Collection: "lock", DefaultTTL: 5 * time.Second})
	return mustStore(t, store, err)
}

func newSQLStoreForTest(t *testing.T, dialect string) Store {
	t.Helper()
	store, err := NewSQLStore(newMemoryLeaseBackend(), SQLStoreOptions{Dialect: dialect, DefaultTTL: 5 * time.Second})
	return mustStore(t, store, err)
}

func newMySQLStoreForTest(t *testing.T) Store {
	t.Helper()
	store, err := NewMySQLStore(newMemoryLeaseBackend(), MySQLStoreOptions{})
	return mustStore(t, store, err)
}

func newPostgreSQLStoreForTest(t *testing.T) Store {
	t.Helper()
	store, err := NewPostgreSQLStore(newMemoryLeaseBackend(), PostgreSQLStoreOptions{})
	return mustStore(t, store, err)
}

func contractTestStoreSave(t *testing.T, store Store) {
	t.Helper()
	key := NewKey(t.Name())
	assertStoreExists(t, store, key, false)
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, key, true)
	if err := store.Delete(key); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, key, false)
}

func contractTestStoreDifferentResources(t *testing.T, store Store) {
	t.Helper()
	first, second := NewKey(t.Name()+"1"), NewKey(t.Name()+"2")
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, true)
	assertStoreExists(t, store, second, false)
	if err := store.Save(second); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, true)
	assertStoreExists(t, store, second, true)
	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, false)
	assertStoreExists(t, store, second, true)
	if err := store.Delete(second); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, false)
	assertStoreExists(t, store, second, false)
}

func contractTestStoreSameResourceConflict(t *testing.T, store Store) {
	t.Helper()
	first, second := NewKey(t.Name()), NewKey(t.Name())
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, true)
	assertStoreExists(t, store, second, false)
	if err := store.Save(second); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("Save(second) error = %v", err)
	}
	assertStoreExists(t, store, first, true)
	assertStoreExists(t, store, second, false)
	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(second); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, false)
	assertStoreExists(t, store, second, true)
}

func contractTestStoreSaveTwice(t *testing.T, store Store) {
	t.Helper()
	key := NewKey(t.Name())
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
}

func contractTestStoreDeleteIsolated(t *testing.T, store Store) {
	t.Helper()
	first, second := NewKey(t.Name()+"1"), NewKey(t.Name()+"2")
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(second); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, true)
	assertStoreExists(t, store, second, false)
}

func contractTestSharedReadFirst(t *testing.T, store SharedStore) {
	t.Helper()
	first, second, writer := NewKey(t.Name()), NewKey(t.Name()), NewKey(t.Name())
	if err := store.SaveRead(first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(second); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(writer); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("writer error = %v", err)
	}
	assertStoreExists(t, store, first, true)
	assertStoreExists(t, store, second, true)
	assertStoreExists(t, store, writer, false)
	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(second); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(writer); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, writer, true)
}

func contractTestSharedWriteFirst(t *testing.T, store SharedStore) {
	t.Helper()
	writer, reader := NewKey(t.Name()), NewKey(t.Name())
	if err := store.Save(writer); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(reader); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("reader error = %v", err)
	}
	assertStoreExists(t, store, writer, true)
	assertStoreExists(t, store, reader, false)
	if err := store.Delete(writer); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(reader); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, reader, true)
}

func contractTestSharedReleaseSequence(t *testing.T, store SharedStore) {
	t.Helper()
	first, second := NewKey(t.Name()), NewKey(t.Name())
	if err := store.SaveRead(first); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(second); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("reader error = %v", err)
	}
	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, false)
	assertStoreExists(t, store, second, false)
}

func contractTestSharedPromotionConflict(t *testing.T, store SharedStore) {
	t.Helper()
	first, second := NewKey(t.Name()), NewKey(t.Name())
	if err := store.SaveRead(first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(second); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(first); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("promotion error = %v", err)
	}
}

func contractTestSharedPromotionAllowed(t *testing.T, store SharedStore) {
	t.Helper()
	first, second := NewKey(t.Name()), NewKey(t.Name())
	if err := store.SaveRead(first); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(second); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("other reader error = %v", err)
	}
	if err := store.Delete(first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(second); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, false)
	assertStoreExists(t, store, second, true)
}

func contractTestSharedDemotion(t *testing.T, store SharedStore) {
	t.Helper()
	first, second := NewKey(t.Name()), NewKey(t.Name())
	if err := store.Save(first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(first); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRead(second); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, first, true)
	assertStoreExists(t, store, second, true)
}

func contractTestExpiration(t *testing.T, store Store, ttl, wait time.Duration) {
	t.Helper()
	key := NewKey(t.Name())
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	if err := store.PutOffExpiration(key, ttl); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, key, true)
	<-time.After(wait)
	assertStoreExists(t, store, key, false)
}

func contractTestAbortAfterExpiration(t *testing.T, store Store) {
	t.Helper()
	key := NewKey(t.Name())
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	if err := store.PutOffExpiration(key, time.Nanosecond); !errors.Is(err, ErrLockExpired) {
		t.Fatalf("error = %v, want ErrLockExpired", err)
	}
}

func contractTestSetExpiration(t *testing.T, store Store) {
	t.Helper()
	key := NewKey(t.Name())
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	if err := store.PutOffExpiration(key, time.Second); err != nil {
		t.Fatal(err)
	}
	remaining, ok := key.RemainingLifetime()
	if !ok || remaining < 0 || remaining > time.Second {
		t.Fatalf("remaining = %v", remaining)
	}
}

func contractTestExpiredLockCleaned(t *testing.T, store Store) {
	t.Helper()
	first, second := NewKey(t.Name()), NewKey(t.Name())
	first.ReduceLifetime(0)
	if err := store.Save(first); !errors.Is(err, ErrLockExpired) {
		t.Fatalf("Save(expired) error = %v", err)
	}
	assertStoreExists(t, store, first, false)
	if err := store.Save(second); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, second, true)
}

func contractTestBlockingLocks(t *testing.T, store BlockingStore) {
	t.Helper()
	owner, waiter := NewKey(t.Name()), NewKey(t.Name())
	if err := store.Save(owner); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(waiter); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("Save(waiter) error = %v", err)
	}
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	go func() { done <- store.WaitAndSave(ctx, waiter) }()
	select {
	case err := <-done:
		t.Fatalf("WaitAndSave returned early: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	if err := store.Delete(owner); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	assertStoreExists(t, store, waiter, true)
}
