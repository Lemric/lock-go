package lock

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestInMemoryStoreContract(t *testing.T) {
	runStoreContract(t, func(t *testing.T) Store {
		t.Helper()
		return NewInMemoryStore()
	})
}

func TestFileStoreContract(t *testing.T) {
	dir := t.TempDir()
	runStoreContract(t, func(t *testing.T) Store {
		t.Helper()
		store, err := NewFileStore(dir)
		if err != nil {
			t.Fatalf("NewFileStore() error = %v", err)
		}
		return store
	})
}

func runStoreContract(t *testing.T, newStore func(*testing.T) Store) {
	t.Helper()

	t.Run("save_exists_delete", func(t *testing.T) {
		store := newStore(t)
		key := NewKey(t.Name())
		assertStoreExists(t, store, key, false)
		if err := store.Save(key); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
		assertStoreExists(t, store, key, true)
		if err := store.Delete(key); err != nil {
			t.Fatalf("Delete() error = %v", err)
		}
		assertStoreExists(t, store, key, false)
	})

	t.Run("different_resources_are_isolated", func(t *testing.T) {
		store := newStore(t)
		first := NewKey(t.Name() + "/first")
		second := NewKey(t.Name() + "/second")
		if err := store.Save(first); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, first, true)
		assertStoreExists(t, store, second, false)
		if err := store.Save(second); err != nil {
			t.Fatal(err)
		}
		if err := store.Delete(first); err != nil {
			t.Fatal(err)
		}
		assertStoreExists(t, store, first, false)
		assertStoreExists(t, store, second, true)
	})

	t.Run("same_resource_different_keys_conflict", func(t *testing.T) {
		store := newStore(t)
		first := NewKey(t.Name())
		second := NewKey(t.Name())
		if err := store.Save(first); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(second); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("second Save() error = %v, want ErrLockConflicted", err)
		}
		assertStoreExists(t, store, first, true)
		assertStoreExists(t, store, second, false)

		if err := store.Delete(first); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(second); err != nil {
			t.Fatalf("Save() after release error = %v", err)
		}
		assertStoreExists(t, store, first, false)
		assertStoreExists(t, store, second, true)
	})

	t.Run("saving_same_key_twice_is_idempotent", func(t *testing.T) {
		store := newStore(t)
		key := NewKey(t.Name())
		if err := store.Save(key); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(key); err != nil {
			t.Fatalf("second Save() error = %v", err)
		}
	})

	t.Run("deleting_unowned_key_does_not_release_owner", func(t *testing.T) {
		store := newStore(t)
		owner := NewKey(t.Name())
		other := NewKey(t.Name())
		if err := store.Save(owner); err != nil {
			t.Fatal(err)
		}
		if err := store.Delete(other); err != nil {
			t.Fatalf("Delete(unowned) error = %v", err)
		}
		assertStoreExists(t, store, owner, true)
		assertStoreExists(t, store, other, false)
	})

	t.Run("resource_comparison_is_case_sensitive", func(t *testing.T) {
		store := newStore(t)
		lower := NewKey(t.Name() + "/resource")
		upper := NewKey(t.Name() + "/RESOURCE")
		if err := store.Save(lower); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(upper); err != nil {
			t.Fatalf("case-distinct resource conflicted: %v", err)
		}
	})

	t.Run("empty_resource_is_lockable", func(t *testing.T) {
		store := newStore(t)
		key := NewKey("")
		if err := store.Save(key); err != nil {
			t.Fatalf("Save(empty resource) error = %v", err)
		}
		assertStoreExists(t, store, key, true)
	})
}

func TestInMemoryStoreSharedLockContract(t *testing.T) {
	runSharedStoreContract(t, NewInMemoryStore())
}

func TestFileStoreSharedLockContract(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runSharedStoreContract(t, store)
}

func runSharedStoreContract(t *testing.T, store SharedStore) {
	t.Helper()

	t.Run("multiple_readers_exclude_writer", func(t *testing.T) {
		resource := t.Name()
		first := NewKey(resource)
		second := NewKey(resource)
		writer := NewKey(resource)
		if err := store.SaveRead(first); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRead(second); err != nil {
			t.Fatalf("second reader error = %v", err)
		}
		if err := store.Save(writer); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("writer error = %v, want ErrLockConflicted", err)
		}
		assertStoreExists(t, store, first, true)
		assertStoreExists(t, store, second, true)
		assertStoreExists(t, store, writer, false)
	})

	t.Run("writer_excludes_reader", func(t *testing.T) {
		resource := t.Name()
		writer := NewKey(resource)
		reader := NewKey(resource)
		if err := store.Save(writer); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRead(reader); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("reader error = %v, want ErrLockConflicted", err)
		}
		assertStoreExists(t, store, writer, true)
		assertStoreExists(t, store, reader, false)
	})

	t.Run("sole_reader_can_promote", func(t *testing.T) {
		resource := t.Name()
		owner := NewKey(resource)
		other := NewKey(resource)
		if err := store.SaveRead(owner); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(owner); err != nil {
			t.Fatalf("promotion error = %v", err)
		}
		if err := store.SaveRead(other); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("other reader error = %v, want ErrLockConflicted", err)
		}
	})

	t.Run("reader_cannot_promote_while_another_reader_exists", func(t *testing.T) {
		resource := t.Name()
		first := NewKey(resource)
		second := NewKey(resource)
		if err := store.SaveRead(first); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRead(second); err != nil {
			t.Fatal(err)
		}
		if err := store.Save(first); !errors.Is(err, ErrLockConflicted) {
			t.Fatalf("promotion error = %v, want ErrLockConflicted", err)
		}
	})

	t.Run("writer_can_demote_and_admit_readers", func(t *testing.T) {
		resource := t.Name()
		owner := NewKey(resource)
		other := NewKey(resource)
		if err := store.Save(owner); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveRead(owner); err != nil {
			t.Fatalf("demotion error = %v", err)
		}
		if err := store.SaveRead(other); err != nil {
			t.Fatalf("reader after demotion error = %v", err)
		}
		assertStoreExists(t, store, owner, true)
		assertStoreExists(t, store, other, true)
	})
}

func TestNullStoreNeverOwnsAnything(t *testing.T) {
	store := NewNullStore()
	key := NewKey("resource")
	if err := store.Save(key); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if err := store.SaveRead(key); err != nil {
		t.Fatalf("SaveRead() error = %v", err)
	}
	if err := store.PutOffExpiration(key, time.Second); err != nil {
		t.Fatalf("PutOffExpiration() error = %v", err)
	}
	if err := store.Delete(key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	assertStoreExists(t, store, key, false)
}

func TestNonExpiringStoresIgnoreTTL(t *testing.T) {
	fileStore, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stores := map[string]Store{
		"in_memory": NewInMemoryStore(),
		"file":      fileStore,
		"null":      NewNullStore(),
	}
	for name, store := range stores {
		t.Run(name, func(t *testing.T) {
			key := NewKey("resource")
			if err := store.Save(key); err != nil {
				t.Fatal(err)
			}
			if err := store.PutOffExpiration(key, time.Nanosecond); err != nil {
				t.Fatalf("PutOffExpiration() error = %v", err)
			}
			if _, ok := key.RemainingLifetime(); ok {
				t.Fatal("non-expiring store changed the key lifetime")
			}
		})
	}
}

func TestFileStoreRejectsARegularFileAsLockDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(path); err == nil {
		t.Fatal("NewFileStore accepted a regular file as lock directory")
	}
}

func TestFileStoreCreatesDirectoryAndSanitizesLockNames(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "nested", "locks")
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatalf("NewFileStore() error = %v", err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("lock directory was not created: info=%v err=%v", info, err)
	}

	resource := `<?go fmt.Println("hello world!")?>`
	key := NewKey(resource)
	if err := store.Save(key); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	want := filepath.Join(dir, fmt.Sprintf("sf.-go-fmt.Println-hello-world-.%s.lock", shortResourceHash(resource)))
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("sanitized lock file %q not created: %v", want, err)
	}
}

func TestFileStoreTruncatesLongSanitizedName(t *testing.T) {
	dir := t.TempDir()
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	resource := strings.Repeat("LongResource", 100)
	key := NewKey(resource)
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	wantPrefix := "sf." + resource[:50] + "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), wantPrefix) {
		t.Fatalf("lock files = %v, want one file prefixed %q", entries, wantPrefix)
	}
}

func TestFileStoreMarksKeyUnserializableWhileItOwnsAnOSHandle(t *testing.T) {
	store, err := NewFileStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := NewKey("resource")
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	if _, err := key.MarshalBinary(); !errors.Is(err, ErrUnserializableKey) {
		t.Fatalf("MarshalBinary() error = %v, want ErrUnserializableKey", err)
	}
}

func TestFileStoreBlockingAcquisitionWaitsForRelease(t *testing.T) {
	dir := t.TempDir()
	ownerStore, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	waiterStore, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	owner := NewKey("resource")
	waiter := NewKey("resource")
	if err := ownerStore.Save(owner); err != nil {
		t.Fatal(err)
	}
	if err := waiterStore.Save(waiter); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("non-blocking Save() error = %v, want ErrLockConflicted", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		done <- waiterStore.WaitAndSave(ctx, waiter)
	}()
	<-started
	select {
	case err := <-done:
		t.Fatalf("WaitAndSave returned before release: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	if err := ownerStore.Delete(owner); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WaitAndSave() error = %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("WaitAndSave did not unblock: %v", ctx.Err())
	}
	assertStoreExists(t, waiterStore, waiter, true)
}

func TestFileStoreBlockingAcquisitionHonorsContextCancellation(t *testing.T) {
	dir := t.TempDir()
	ownerStore, _ := NewFileStore(dir)
	waiterStore, _ := NewFileStore(dir)
	owner := NewKey("resource")
	if err := ownerStore.Save(owner); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := waiterStore.WaitAndSave(ctx, NewKey("resource"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WaitAndSave() error = %v, want context.Canceled", err)
	}
}

func TestInMemoryStoreAllowsExactlyOneConcurrentWriter(t *testing.T) {
	store := NewInMemoryStore()
	const contenders = 32
	start := make(chan struct{})
	var acquired atomic.Int32
	var unexpected atomic.Int32
	var wg sync.WaitGroup
	wg.Add(contenders)
	for i := 0; i < contenders; i++ {
		go func() {
			defer wg.Done()
			<-start
			err := store.Save(NewKey("shared-resource"))
			switch {
			case err == nil:
				acquired.Add(1)
			case errors.Is(err, ErrLockConflicted):
			default:
				unexpected.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := acquired.Load(); got != 1 {
		t.Fatalf("successful writers = %d, want 1", got)
	}
	if got := unexpected.Load(); got != 0 {
		t.Fatalf("unexpected errors = %d, want 0", got)
	}
}

func TestOpenStoreSupportsPortableDSNs(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		kind string
	}{
		{"memory", "in-memory", "memory"},
		{"null", "null", "null"},
		{"default_file", "flock", "file"},
		{"explicit_file_path", "flock://" + filepath.ToSlash(t.TempDir()), "file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, err := OpenStore(tt.dsn)
			if err != nil {
				t.Fatalf("OpenStore(%q) error = %v", tt.dsn, err)
			}
			switch tt.kind {
			case "memory":
				if _, ok := store.(*InMemoryStore); !ok {
					t.Fatalf("OpenStore(%q) returned %T, want *InMemoryStore", tt.dsn, store)
				}
			case "null":
				if _, ok := store.(*NullStore); !ok {
					t.Fatalf("OpenStore(%q) returned %T, want *NullStore", tt.dsn, store)
				}
			case "file":
				if _, ok := store.(*FileStore); !ok {
					t.Fatalf("OpenStore(%q) returned %T, want *FileStore", tt.dsn, store)
				}
			}
		})
	}
}

func TestOpenStoreRejectsUnknownDSN(t *testing.T) {
	for _, dsn := range []string{"unknown", "unsupported://localhost"} {
		t.Run(dsn, func(t *testing.T) {
			_, err := OpenStore(dsn)
			if !errors.Is(err, ErrUnsupportedStore) {
				t.Fatalf("OpenStore(%q) error = %v, want ErrUnsupportedStore", dsn, err)
			}
		})
	}
}

func assertStoreExists(t *testing.T, store Store, key *Key, want bool) {
	t.Helper()
	got, err := store.Exists(key)
	if err != nil {
		t.Fatalf("Exists(%q) error = %v", key, err)
	}
	if got != want {
		t.Fatalf("Exists(%q) = %v, want %v", key, got, want)
	}
}

func shortResourceHash(resource string) string {
	sum := sha256.Sum256([]byte(resource))
	return strings.ReplaceAll(base64.StdEncoding.EncodeToString(sum[:])[:7], "/", "_")
}
