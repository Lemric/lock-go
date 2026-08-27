package lock

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNullStoreTestOneToOne(t *testing.T) {
	t.Run("testExistsAlwaysReturnsFalse", func(t *testing.T) {
		assertStoreExists(t, NewNullStore(), NewKey("foo"), false)
	})
	t.Run("testSaveDoesNothing", func(t *testing.T) {
		store, key := NewNullStore(), NewKey("foo")
		if err := store.Save(key); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, key, false)
	})
}

func TestFlockStoreTestOneToOne(t *testing.T) {
	t.Run("testConstructWhenRepositoryCannotBeCreated", func(t *testing.T) {
		parent := t.TempDir()
		file := filepath.Join(parent, "file")
		if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewFileStore(filepath.Join(file, "a", "b")); err == nil {
			t.Fatal("expected constructor error")
		}
	})
	t.Run("testConstructWhenRepositoryIsNotWriteable", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
		_, err := NewFileStore(dir)
		if err == nil && os.Geteuid() != 0 {
			t.Fatal("expected non-writable directory error")
		}
	})
	t.Run("testConstructWithSubdir", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "sf-flock")
		if _, err := NewFileStore(dir); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatalf("info=%v err=%v", info, err)
		}
	})
	t.Run("testSaveSanitizeName", func(t *testing.T) {
		dir := t.TempDir()
		store, err := NewFileStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		resource := `<?tool echo "% hello word ! %" ?>`
		if err := store.Save(NewKey(resource)); err != nil {
			t.Fatal(err)
		}
		want := "sf.-tool-echo-hello-word-." + shortResourceHash(resource) + ".lock"
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("testSaveSanitizeLongName", func(t *testing.T) {
		dir := t.TempDir()
		store, err := NewFileStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		resource := strings.Repeat("Package-Lock-Tests-Store-FileStoreTest", 100)
		if err := store.Save(NewKey(resource)); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "sf."+resource[:50]+".") {
			t.Fatalf("entries=%v", entries)
		}
	})
}

func TestRedisStoreFamilyOneToOne(t *testing.T) {
	classes := []string{
		"PredisStoreWithExceptionsTest", "PredisStoreWithoutExceptionsTest", "RedisArrayStoreTest",
		"RedisClusterStoreTest", "RedisStoreTest", "RelayClusterStoreTest", "RelayStoreTest",
	}
	for _, class := range classes {
		t.Run(class+"/testBackwardCompatibility", func(t *testing.T) {
			backend := newMemoryLeaseBackend()
			resource := t.Name()
			if err := backend.Acquire(context.Background(), resource, "legacy-token", BackendWrite, 5*time.Second, false); err != nil {
				t.Fatal(err)
			}
			store, err := NewRedisStore(backend, 5*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.Save(NewKey(resource)); !errors.Is(err, ErrLockConflicted) {
				t.Fatalf("Save() error=%v", err)
			}
		})
	}
	t.Run("RedisStoreTest/testInvalidTtl", func(t *testing.T) {
		if _, err := NewRedisStore(newMemoryLeaseBackend(), -time.Second); !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("error=%v", err)
		}
	})
}

func TestMemcachedStoreTestOneToOne(t *testing.T) {
	t.Run("testAbortAfterExpiration", func(t *testing.T) {
		// The external method overrides the trait and is skipped because Memcached
		// only accepts whole-second TTLs. The Go contract verifies that limit.
		store := newMemcachedStoreForTest(t)
		if err := store.PutOffExpiration(NewKey("toto"), 100*time.Millisecond); !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("testInvalidTtl", func(t *testing.T) {
		store := newMemcachedStoreForTest(t)
		if err := store.PutOffExpiration(NewKey("toto"), 100*time.Millisecond); !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("error=%v", err)
		}
	})
}

func TestSemaphoreStoreTestOneToOne(t *testing.T) {
	t.Run("testResourceRemoval", func(t *testing.T) {
		backend := newMemoryLeaseBackend()
		store, err := NewSemaphoreStore("", backend)
		if err != nil {
			t.Fatal(err)
		}
		key := NewKey(t.Name())
		if err := store.WaitAndSave(context.Background(), key); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, key, true)
		if err := store.Delete(key); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, key, false)
	})
	t.Run("testProjectIdSeparatesLocks", func(t *testing.T) {
		backend := newMemoryLeaseBackend()
		first, err := NewSemaphoreStore("project-a", backend)
		if err != nil {
			t.Fatal(err)
		}
		second, err := NewSemaphoreStore("project-b", backend)
		if err != nil {
			t.Fatal(err)
		}
		if err := first.Save(NewKey("same")); err != nil {
			t.Fatal(err)
		}
		if err := second.Save(NewKey("same")); err != nil {
			t.Fatalf("project-scoped lock conflicted: %v", err)
		}
	})
	t.Run("testSameProjectIdCollidesOnSameKey", func(t *testing.T) {
		backend := newMemoryLeaseBackend()
		first, _ := NewSemaphoreStore("shared-project", backend)
		second, _ := NewSemaphoreStore("shared-project", backend)
		if err := first.Save(NewKey("same")); err != nil {
			t.Fatal(err)
		}
		if err := second.Save(NewKey("same")); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("error=%v", err)
		}
	})
}

func TestZooKeeperStoreTestOneToOne(t *testing.T) {
	t.Run("testCreateConnection", func(t *testing.T) {
		cases := []struct{ name, dsn string }{
			{"single_host", "zookeeper://localhost:2181"},
			{"multiple_hosts", "zookeeper://localhost:2181,localhost:2181"},
			{"extra_attributes", "zookeeper://localhost:2181/path?option=value"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ParseZooKeeperDSN(tc.dsn); err != nil {
					t.Fatal(err)
				}
			})
		}
	})
	resources := []struct{ name, resource string }{
		{"testSaveSucceedsWhenPathContainsMoreThanOneNode", "/baseNode/lockNode"},
		{"testSaveSucceedsWhenPathContainsOneNode", "/baseNode"},
		{"testRootPathIsLockable", "/"},
		{"testEmptyStringIsLockable", ""},
	}
	for _, tc := range resources {
		t.Run(tc.name, func(t *testing.T) {
			store, err := NewZooKeeperStore(newMemoryLeaseBackend(), "/")
			if err != nil {
				t.Fatal(err)
			}
			key := NewKey(tc.resource)
			if err := store.Save(key); err != nil {
				t.Fatal(err)
			}
			assertStoreExists(t, store, key, true)
			if err := store.Delete(key); err != nil {
				t.Fatal(err)
			}
			assertStoreExists(t, store, key, false)
		})
	}
	t.Run("testSaveSucceedsWhenPathsContainSameFirstNode", func(t *testing.T) {
		store, err := NewZooKeeperStore(newMemoryLeaseBackend(), "/")
		if err != nil {
			t.Fatal(err)
		}
		child, parent := NewKey("foo/bar"), NewKey("foo")
		if err := store.Save(child); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, child, true)
		assertStoreExists(t, store, parent, false)
		if err := store.Save(parent); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, parent, true)
		if err := store.Delete(parent); err != nil {
			t.Fatal(err)
		}
		if err := store.Delete(child); err != nil {
			t.Fatal(err)
		}
	})
}

func TestPostgreSQLStoreFamilyOneToOne(t *testing.T) {
	classes := []string{"PostgreSqlStoreTest", "DoctrineDbalPostgreSqlStoreTest"}
	for _, class := range classes {
		t.Run(class+"/testInvalidDriver", func(t *testing.T) {
			cases := []string{"sqlite_dsn"}
			if class == "DoctrineDbalPostgreSqlStoreTest" {
				cases = append(cases, "sqlite_connection")
			}
			for _, source := range cases {
				t.Run(source, func(t *testing.T) {
					if _, err := NewPostgreSQLStore(newMemoryLeaseBackend(), PostgreSQLStoreOptions{Driver: "sqlite"}); err == nil {
						t.Fatal("expected invalid driver")
					}
				})
			}
		})
		t.Run(class+"/testSaveAfterConflict", func(t *testing.T) { contractAdvisorySaveAfterConflict(t, false) })
		t.Run(class+"/testWaitAndSaveAfterConflictReleasesLockFromInternalStore", func(t *testing.T) { contractAdvisoryWaitAfterFailure(t, false) })
		t.Run(class+"/testWaitAndSaveReadAfterConflictReleasesLockFromInternalStore", func(t *testing.T) { contractAdvisoryWaitAfterFailure(t, true) })
	}
}

func contractAdvisorySaveAfterConflict(t *testing.T, mysql bool) {
	t.Helper()
	backend := newMemoryLeaseBackend()
	var first, second Store
	var err error
	if mysql {
		first, err = NewMySQLStore(backend, MySQLStoreOptions{})
		if err == nil {
			second, err = NewMySQLStore(backend, MySQLStoreOptions{})
		}
	} else {
		first, err = NewPostgreSQLStore(backend, PostgreSQLStoreOptions{})
		if err == nil {
			second, err = NewPostgreSQLStore(backend, PostgreSQLStoreOptions{})
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	key := NewKey(t.Name())
	if err := first.Save(key); err != nil {
		t.Fatal(err)
	}
	if err := second.Save(NewKey(t.Name())); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("error=%v", err)
	}
	if err := first.Delete(key); err != nil {
		t.Fatal(err)
	}
	contender := NewKey(t.Name())
	if err := second.Save(contender); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, second, contender, true)
}

func contractAdvisoryWaitAfterFailure(t *testing.T, read bool) {
	t.Helper()
	backend := newMemoryLeaseBackend()
	ownerStore := newPostgreSQLStoreForTestWithBackend(t, backend)
	waiterStore := newPostgreSQLStoreForTestWithBackend(t, backend)
	owner := NewKey(t.Name())
	if err := ownerStore.Save(owner); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	waiter := NewKey(t.Name())
	var err error
	if read {
		err = waiterStore.(BlockingSharedStore).WaitAndSaveRead(ctx, waiter)
	} else {
		err = waiterStore.(BlockingStore).WaitAndSave(ctx, waiter)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("wait error=%v", err)
	}
	if err := ownerStore.Delete(owner); err != nil {
		t.Fatal(err)
	}
	if read {
		err = waiterStore.(BlockingSharedStore).WaitAndSaveRead(context.Background(), waiter)
	} else {
		err = waiterStore.(BlockingStore).WaitAndSave(context.Background(), waiter)
	}
	if err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, waiterStore, waiter, true)
}

func newPostgreSQLStoreForTestWithBackend(t *testing.T, backend *memoryLeaseBackend) Store {
	t.Helper()
	store, err := NewPostgreSQLStore(backend, PostgreSQLStoreOptions{})
	return mustStore(t, store, err)
}
