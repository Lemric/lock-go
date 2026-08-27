package lock

import (
	"testing"
)

func TestStoreFactoryTestOneToOne(t *testing.T) {
	factory := NewStoreFactory(newMemoryLeaseBackend())
	t.Run("testCreateStore", func(t *testing.T) {
		cases := []struct{ name, dsn, want string }{
			{"semaphore_short", "semaphore", "semaphore"}, {"semaphore_project", "semaphore://project-id", "semaphore"},
			{"memcached_url", "memcached://server.com", "memcached"}, {"memcached_hosts", "memcached:?host[localhost]&host[localhost:12345]", "memcached"},
			{"redis", "redis://localhost", "redis"}, {"redis_lazy", "redis://localhost?lazy=1", "redis"},
			{"redis_cluster", "redis://localhost?redis_cluster=1", "redis"}, {"redis_cluster_lazy", "redis://localhost?redis_cluster=1&lazy=1", "redis"},
			{"redis_hosts_cluster", "redis:?host[localhost]&host[localhost:6379]&redis_cluster=1", "redis"},
			{"sqlite_file", "sqlite:/tmp/sqlite.db", "sql"}, {"sqlite_memory", "sqlite::memory:", "sql"},
			{"pdo_mysql", "mysql:host=localhost;dbname=test;", "sql"}, {"pdo_pgsql", "pgsql:host=localhost;dbname=test;", "sql"},
			{"pdo_pg_advisory", "pgsql+advisory:host=localhost;dbname=test;", "postgres"}, {"pdo_mysql_advisory", "mysql+advisory:host=localhost;dbname=test;", "mysql"},
			{"oci", "oci:host=localhost;dbname=test;", "sql"}, {"sqlsrv", "sqlsrv:server=localhost;Database=test", "sql"},
			{"dbal_mysql", "mysql://server.com/test", "sql"}, {"dbal_mysql2", "mysql2://server.com/test", "sql"},
			{"dbal_pgsql", "pgsql://server.com/test", "sql"}, {"dbal_postgres", "postgres://server.com/test", "sql"},
			{"dbal_postgresql", "postgresql://server.com/test", "sql"}, {"dbal_sqlite", "sqlite:///tmp/test", "sql"},
			{"dbal_sqlite3", "sqlite3:///tmp/test", "sql"}, {"dbal_oci8", "oci8://server.com/test", "sql"},
			{"dbal_mssql", "mssql://server.com/test", "sql"},
			{"dbal_mysql_advisory", "mysql+advisory://server.com/test", "mysql"}, {"dbal_mysql2_advisory", "mysql2+advisory://server.com/test", "mysql"},
			{"dbal_pgsql_advisory", "pgsql+advisory://server.com/test", "postgres"}, {"dbal_postgres_advisory", "postgres+advisory://server.com/test", "postgres"},
			{"dbal_postgresql_advisory", "postgresql+advisory://server.com/test", "postgres"},
			{"dynamodb", "dynamodb://default", "dynamodb"},
			{"in_memory", "in-memory", "memory"}, {"flock", "flock", "file"}, {"flock_path", "flock:///tmp", "file"}, {"null", "null", "null"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store, err := factory.Open(tc.dsn)
				if err != nil {
					t.Fatal(err)
				}
				assertStoreKind(t, store, tc.want)
			})
		}
		backendCases := []struct {
			name string
			kind StoreBackendKind
			want string
		}{
			{"redis_connection", StoreBackendRedis, "redis"}, {"predis_connection", StoreBackendRedis, "redis"},
			{"memcached_connection", StoreBackendMemcached, "memcached"},
		}
		for _, tc := range backendCases {
			t.Run(tc.name, func(t *testing.T) {
				store, err := factory.FromBackend(tc.kind, false)
				if err != nil {
					t.Fatal(err)
				}
				assertStoreKind(t, store, tc.want)
			})
		}
	})
	t.Run("testCreateStoreForPdoConnectionWithoutAdvisory", func(t *testing.T) {
		store, err := factory.FromSQLDriver("sqlite", false)
		if err != nil {
			t.Fatal(err)
		}
		assertStoreKind(t, store, "sql")
	})
	t.Run("testCreateAdvisoryStoreRejectsUnsupportedPdoDriver", func(t *testing.T) {
		if _, err := factory.FromSQLDriver("sqlite", true); err == nil {
			t.Fatal("expected unsupported advisory driver")
		}
	})
	t.Run("testCreateAdvisoryStoreForPgsqlPdoConnection", func(t *testing.T) {
		store, err := factory.FromSQLDriver("pgsql", true)
		if err != nil {
			t.Fatal(err)
		}
		assertStoreKind(t, store, "postgres")
	})
	t.Run("testCreateAdvisoryStoreForMysqlPdoConnection", func(t *testing.T) {
		store, err := factory.FromSQLDriver("mysql", true)
		if err != nil {
			t.Fatal(err)
		}
		assertStoreKind(t, store, "mysql")
	})
	t.Run("testCreateStoreForDbalConnectionWithoutAdvisory", func(t *testing.T) {
		store, err := factory.FromSQLPlatform(SQLPlatformSQLite, "", false)
		if err != nil {
			t.Fatal(err)
		}
		assertStoreKind(t, store, "sql")
	})
	t.Run("testCreateAdvisoryStoreForDbalConnection", func(t *testing.T) {
		cases := []struct {
			name          string
			platform      SQLPlatform
			version, want string
		}{
			{"PostgreSQL", SQLPlatformPostgreSQL, "16.0", "postgres"}, {"MySQL", SQLPlatformMySQL, "8.0.0", "mysql"}, {"MariaDB", SQLPlatformMariaDB, "10.6.0-MariaDB", "mysql"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store, err := factory.FromSQLPlatform(tc.platform, tc.version, true)
				if err != nil {
					t.Fatal(err)
				}
				assertStoreKind(t, store, tc.want)
			})
		}
	})
	t.Run("testCreateAdvisoryStoreRejectsUnsupportedDbalPlatform", func(t *testing.T) {
		if _, err := factory.FromSQLPlatform(SQLPlatformSQLite, "", true); err == nil {
			t.Fatal("expected unsupported advisory platform")
		}
	})
	t.Run("testCreateSemaphoreStoreDecodesProjectId", func(t *testing.T) {
		store, err := factory.Open("semaphore://my%20project%2Fid")
		if err != nil {
			t.Fatal(err)
		}
		semaphore, ok := store.(*SemaphoreStore)
		if !ok {
			t.Fatalf("store=%T", store)
		}
		if semaphore.ProjectID() != "my project/id" {
			t.Fatalf("project=%q", semaphore.ProjectID())
		}
	})
}

func TestRedisProxyStoreFactoryTestCreateStore(t *testing.T) {
	factory := NewStoreFactory(newMemoryLeaseBackend())
	store, err := factory.FromBackend(StoreBackendRedisProxy, false)
	if err != nil {
		t.Fatal(err)
	}
	assertStoreKind(t, store, "redis")
}

func TestZooKeeperStoreFactoryTestOneToOne(t *testing.T) {
	factory := NewStoreFactory(newMemoryLeaseBackend())
	for _, tc := range []struct{ name, dsn string }{
		{"testCreateZooKeeperStore", "zookeeper://localhost:2181"},
		{"testCreateZooKeeperStoreAsDsn", "zookeeper://localhost:2181"},
		{"testCreateZooKeeperStoreWithMultipleHosts", "zookeeper://localhost01,localhost02:2181"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := factory.Open(tc.dsn)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := store.(*ZooKeeperStore); !ok {
				t.Fatalf("store=%T", store)
			}
		})
	}
}

func assertStoreKind(t *testing.T, store Store, want string) {
	t.Helper()
	ok := false
	switch want {
	case "memory":
		_, ok = store.(*InMemoryStore)
	case "null":
		_, ok = store.(*NullStore)
	case "file":
		_, ok = store.(*FileStore)
	case "redis":
		_, ok = store.(*RedisStore)
	case "memcached":
		_, ok = store.(*MemcachedStore)
	case "sql":
		_, ok = store.(*SQLStore)
	case "mysql":
		_, ok = store.(*MySQLStore)
	case "postgres":
		_, ok = store.(*PostgreSQLStore)
	case "semaphore":
		_, ok = store.(*SemaphoreStore)
	case "dynamodb":
		_, ok = store.(*DynamoDBStore)
	}
	if !ok {
		t.Fatalf("store=%T, want %s store", store, want)
	}
}
