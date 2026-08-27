package lock

import (
	"errors"
	"testing"
	"time"
)

func TestPdoStoreTestOneToOne(t *testing.T) {
	t.Run("testAbortAfterExpiration", func(t *testing.T) {
		store := newSQLStoreForTest(t, "sqlite")
		if err := store.PutOffExpiration(NewKey("toto"), 100*time.Millisecond); !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("testInvalidTtl", func(t *testing.T) {
		store := newSQLStoreForTest(t, "sqlite")
		if err := store.PutOffExpiration(NewKey("toto"), 100*time.Millisecond); !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("testInvalidTtlConstruct", func(t *testing.T) {
		_, err := NewSQLStore(newMemoryLeaseBackend(), SQLStoreOptions{Dialect: "sqlite", DefaultTTL: 100 * time.Millisecond})
		if !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("testDsnWithSQLite", func(t *testing.T) {
		for _, tc := range []struct{ name, dsn string }{{"SQLite_file", "sqlite:/tmp/sqlite-lock.db"}, {"SQLite_in_memory", "sqlite::memory:"}} {
			t.Run(tc.name, func(t *testing.T) { contractSQLDSNSave(t, tc.dsn) })
		}
	})
	t.Run("testDsnWithPostgreSQL", func(t *testing.T) { contractSQLDSNSave(t, "pgsql:host=localhost;user=postgres;password=password") })
	t.Run("testSaveDoesNotAbortSurroundingPostgresTransactionOnLockContention", contractSQLTransactionSurvivesConflict)
	t.Run("testSavePostgresRefreshesSameKeyInsideTransaction", contractSQLRefreshSameKeyInTransaction)
}

func TestDoctrineDbalStoreTestOneToOne(t *testing.T) {
	t.Run("testAbortAfterExpiration", func(t *testing.T) {
		store := newSQLStoreForTest(t, "sqlite")
		if err := store.PutOffExpiration(NewKey("toto"), 100*time.Millisecond); !errors.Is(err, ErrInvalidTTL) {
			t.Fatalf("error=%v", err)
		}
	})
	t.Run("testDsnWithSQLite", func(t *testing.T) {
		for _, tc := range []struct{ name, dsn string }{
			{"SQLite_file", "sqlite://localhost/tmp/sqlite-lock.db"},
			{"SQLite3_file", "sqlite3:///tmp/sqlite3-lock.db"},
			{"SQLite_in_memory", "sqlite://localhost/:memory:"},
		} {
			t.Run(tc.name, func(t *testing.T) { contractSQLDSNSave(t, tc.dsn) })
		}
	})
	t.Run("testDsnWithPostgreSQL", func(t *testing.T) { contractSQLDSNSave(t, "pgsql://postgres:password@localhost") })
	t.Run("testSaveDoesNotAbortSurroundingPostgresTransactionOnLockContention", contractSQLTransactionSurvivesConflict)
	t.Run("testSavePostgresRefreshesSameKeyInsideTransaction", contractSQLRefreshSameKeyInTransaction)
	t.Run("testCreatesTableInTransaction", func(t *testing.T) {
		for _, platform := range []string{"postgresql", "sqlite", "sqlserver"} {
			t.Run(platform, func(t *testing.T) {
				backend := newMemoryLeaseBackend()
				backend.requireTable = true
				backend.missingTableFailures = 1
				backend.transactionActive = true
				backend.supportsTransactionalDDL = true
				store, err := NewSQLStore(backend, SQLStoreOptions{Dialect: platform, DefaultTTL: 5 * time.Second})
				if err != nil {
					t.Fatal(err)
				}
				if err := store.Save(NewKey(t.Name())); err != nil {
					t.Fatal(err)
				}
				assertStringSequence(t, backend.schemaCalls, []string{"insert_missing_table", "create_table", "insert"})
			})
		}
	})
	t.Run("testTableCreationInTransactionNotSupported", func(t *testing.T) {
		backend := newMemoryLeaseBackend()
		backend.missingTableFailures = 1
		backend.transactionActive = true
		backend.supportsTransactionalDDL = false
		store, err := NewSQLStore(backend, SQLStoreOptions{Dialect: "generic", DefaultTTL: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Save(NewKey(t.Name())); err != nil {
			t.Fatalf("error=%v", err)
		}
		if containsString(backend.schemaCalls, "create_table") {
			t.Fatal("created table inside unsupported transaction")
		}
	})
	t.Run("testCreatesTableOutsideTransaction", func(t *testing.T) {
		backend := newMemoryLeaseBackend()
		backend.requireTable = true
		backend.missingTableFailures = 1
		backend.transactionActive = false
		store, err := NewSQLStore(backend, SQLStoreOptions{Dialect: "generic", DefaultTTL: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Save(NewKey(t.Name())); err != nil {
			t.Fatal(err)
		}
		assertStringSequence(t, backend.schemaCalls, []string{"insert_missing_table", "create_table", "insert"})
	})
	t.Run("testConfigureSchemaDifferentDatabase", func(t *testing.T) {
		store := newSQLStoreForTest(t, "sqlite").(*SQLStore)
		schema := NewSQLSchema()
		store.ConfigureSchema(schema, func() bool { return false })
		if schema.HasTable("lock_keys") {
			t.Fatal("lock_keys unexpectedly configured")
		}
	})
	t.Run("testConfigureSchemaSameDatabase", func(t *testing.T) {
		store := newSQLStoreForTest(t, "sqlite").(*SQLStore)
		schema := NewSQLSchema()
		store.ConfigureSchema(schema, func() bool { return true })
		if !schema.HasTable("lock_keys") {
			t.Fatal("lock_keys not configured")
		}
	})
	t.Run("testConfigureSchemaTableExists", func(t *testing.T) {
		store := newSQLStoreForTest(t, "sqlite").(*SQLStore)
		schema := NewSQLSchema()
		schema.AddTable("lock_keys", nil)
		store.ConfigureSchema(schema, func() bool { return true })
		if got := schema.Columns("lock_keys"); len(got) != 0 {
			t.Fatalf("columns=%v", got)
		}
	})
}

func contractSQLDSNSave(t *testing.T, dsn string) {
	t.Helper()
	options, err := ParseSQLStoreDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewSQLStore(newMemoryLeaseBackend(), options)
	if err != nil {
		t.Fatal(err)
	}
	key := NewKey(t.Name())
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, key, true)
}

func contractSQLTransactionSurvivesConflict(t *testing.T) {
	t.Helper()
	backend := newMemoryLeaseBackend()
	options := SQLStoreOptions{Dialect: "postgresql", DefaultTTL: 5 * time.Second, Transactional: true}
	store, err := NewSQLStore(backend, options)
	if err != nil {
		t.Fatal(err)
	}
	owner, contender := NewKey(t.Name()), NewKey(t.Name())
	if err := store.Save(owner); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(contender); !errors.Is(err, ErrLockConflicted) {
		t.Fatalf("error=%v", err)
	}
	if err := store.Save(NewKey(t.Name() + "/alive")); err != nil {
		t.Fatalf("transaction unusable after conflict: %v", err)
	}
}

func contractSQLRefreshSameKeyInTransaction(t *testing.T) {
	t.Helper()
	store := newSQLStoreForTest(t, "postgresql")
	key := NewKey(t.Name())
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(key); err != nil {
		t.Fatal(err)
	}
	assertStoreExists(t, store, key, true)
}

func assertStringSequence(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) < len(want) {
		t.Fatalf("calls=%v want prefix=%v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("calls=%v want prefix=%v", got, want)
		}
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
