package lock

import (
	"fmt"
	"net/url"
	"strings"
)

type StoreBackendKind uint8

const (
	StoreBackendRedis StoreBackendKind = iota
	StoreBackendMemcached
	StoreBackendRedisProxy
)

type SQLPlatform uint8

const (
	SQLPlatformSQLite SQLPlatform = iota
	SQLPlatformPostgreSQL
	SQLPlatformMySQL
	SQLPlatformMariaDB
)

type StoreFactory struct{ backend LeaseBackend }

func NewStoreFactory(backend LeaseBackend) *StoreFactory { return &StoreFactory{backend: backend} }

func (f *StoreFactory) Open(dsn string) (Store, error) {
	lower := strings.ToLower(dsn)
	switch {
	case dsn == "in-memory", dsn == "null", dsn == "flock", strings.HasPrefix(dsn, "flock://"):
		return OpenStore(dsn)
	case dsn == "semaphore":
		return NewSemaphoreStore("", f.backend)
	case strings.HasPrefix(lower, "semaphore://"):
		project, err := url.PathUnescape(strings.TrimPrefix(dsn, "semaphore://"))
		if err != nil {
			return nil, err
		}
		return NewSemaphoreStore(project, f.backend)
	case strings.HasPrefix(lower, "redis:"):
		return NewRedisStore(f.backend, remoteDefaultTTL)
	case strings.HasPrefix(lower, "memcached:"):
		return NewMemcachedStore(f.backend, remoteDefaultTTL)
	case strings.HasPrefix(lower, "zookeeper://"):
		options, err := ParseZooKeeperDSN(dsn)
		if err != nil {
			return nil, err
		}
		return NewZooKeeperStore(f.backend, options.Path)
	case strings.HasPrefix(lower, "dynamodb://"):
		return NewDynamoDBStore(f.backend, remoteDefaultTTL)
	case strings.HasPrefix(lower, "mysql+advisory:"), strings.HasPrefix(lower, "mysql2+advisory:"):
		return NewMySQLStore(f.backend, MySQLStoreOptions{})
	case strings.HasPrefix(lower, "pgsql+advisory:"), strings.HasPrefix(lower, "postgres+advisory:"), strings.HasPrefix(lower, "postgresql+advisory:"):
		return NewPostgreSQLStore(f.backend, PostgreSQLStoreOptions{})
	case isSQLDSN(lower):
		options, err := ParseSQLStoreDSN(dsn)
		if err != nil {
			return nil, err
		}
		return NewSQLStore(f.backend, options)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedStore, dsn)
	}
}

func isSQLDSN(dsn string) bool {
	for _, prefix := range []string{"sqlite:", "sqlite3:", "mysql:", "mysql2:", "pgsql:", "postgres:", "postgresql:", "oci:", "oci8:", "sqlsrv:", "mssql:"} {
		if strings.HasPrefix(dsn, prefix) {
			return true
		}
	}
	return false
}

func (f *StoreFactory) FromBackend(kind StoreBackendKind, advisory bool) (Store, error) {
	switch kind {
	case StoreBackendRedis, StoreBackendRedisProxy:
		if advisory {
			return nil, fmt.Errorf("lock: Redis has no advisory lock mode")
		}
		return NewRedisStore(f.backend, remoteDefaultTTL)
	case StoreBackendMemcached:
		if advisory {
			return nil, fmt.Errorf("lock: Memcached has no advisory lock mode")
		}
		return NewMemcachedStore(f.backend, remoteDefaultTTL)
	default:
		return nil, fmt.Errorf("%w: backend kind %d", ErrUnsupportedStore, kind)
	}
}

func (f *StoreFactory) FromSQLDriver(driver string, advisory bool) (Store, error) {
	driver = strings.ToLower(driver)
	if !advisory {
		return NewSQLStore(f.backend, SQLStoreOptions{Dialect: driver, DefaultTTL: remoteDefaultTTL})
	}
	switch driver {
	case "mysql", "mysqli", "pdo_mysql":
		return NewMySQLStore(f.backend, MySQLStoreOptions{Driver: "mysql"})
	case "pgsql", "postgres", "postgresql", "pdo_pgsql":
		return NewPostgreSQLStore(f.backend, PostgreSQLStoreOptions{Driver: "pgsql"})
	default:
		return nil, fmt.Errorf("lock: advisory locks unsupported for SQL driver %q", driver)
	}
}

func (f *StoreFactory) FromSQLPlatform(platform SQLPlatform, version string, advisory bool) (Store, error) {
	if !advisory {
		dialect := "sqlite"
		switch platform {
		case SQLPlatformPostgreSQL:
			dialect = "postgresql"
		case SQLPlatformMySQL, SQLPlatformMariaDB:
			dialect = "mysql"
		}
		return NewSQLStore(f.backend, SQLStoreOptions{Dialect: dialect, DefaultTTL: remoteDefaultTTL})
	}
	switch platform {
	case SQLPlatformPostgreSQL:
		return NewPostgreSQLStore(f.backend, PostgreSQLStoreOptions{})
	case SQLPlatformMySQL, SQLPlatformMariaDB:
		return NewMySQLStore(f.backend, MySQLStoreOptions{ServerVersion: version})
	default:
		return nil, fmt.Errorf("lock: advisory locks unsupported for SQL platform")
	}
}
