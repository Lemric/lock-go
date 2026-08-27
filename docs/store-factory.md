# Store Factory and DSNs

There are two factory layers:

 * `Factory` creates `Lock` values from an already configured `Store`;
 * `StoreFactory` selects a store adapter from a DSN, backend kind, SQL driver,
   or SQL platform.

## Lock factory

```go
factory := lock.NewFactory(store)

defaultLock := factory.CreateDefault("resource")
customLock := factory.Create("resource", 30*time.Second, false)
fromKey := factory.CreateFromKey(key, 30*time.Second, false)
```

`CreateDefault` uses `DefaultTTL` and `autoRelease == true`.

## Local DSNs

`OpenStore` constructs stores that need no external backend:

| DSN | Result |
| --- | --- |
| `in-memory` | new `InMemoryStore` |
| `null` | new `NullStore` |
| `flock` | `FileStore` in the OS temporary directory |
| `flock:///var/run/app/locks` | `FileStore` at the selected path |

```go
store, err := lock.OpenStore("flock:///var/run/app/locks")
```

Unknown DSNs wrap `ErrUnsupportedStore`.

## Backend-aware StoreFactory

```go
factory := lock.NewStoreFactory(backend)
store, err := factory.Open("redis://locks")
```

Supported families are:

| DSN family | Adapter |
| --- | --- |
| `in-memory`, `null`, `flock` | local stores |
| `semaphore`, `semaphore://project` | `SemaphoreStore` |
| `redis:` | `RedisStore` |
| `memcached:` | `MemcachedStore` |
| `zookeeper://` | `ZooKeeperStore` |
| `dynamodb://` | `DynamoDBStore` |
| `mysql+advisory:`, `mysql2+advisory:` | `MySQLStore` |
| `pgsql+advisory:`, `postgres+advisory:`, `postgresql+advisory:` | `PostgreSQLStore` |
| SQLite/MySQL/PostgreSQL/Oracle/SQL Server DSNs | `SQLStore` |

The DSN selects semantics; this standard-library-only module does not open a
network or database connection itself. The `LeaseBackend` passed to
`NewStoreFactory` performs all storage I/O.

## Select by backend kind

```go
store, err := factory.FromBackend(lock.StoreBackendRedis, false)
```

Available kinds are `StoreBackendRedis`, `StoreBackendRedisProxy`, and
`StoreBackendMemcached`. Advisory mode is rejected for these backends.

## Select by SQL driver

```go
tableStore, err := factory.FromSQLDriver("pgsql", false)
advisoryStore, err := factory.FromSQLDriver("pgsql", true)
```

Non-advisory mode creates `SQLStore`. Advisory mode recognizes MySQL driver
names (`mysql`, `mysqli`, `pdo_mysql`) and PostgreSQL names (`pgsql`, `postgres`,
`postgresql`, `pdo_pgsql`).

## Select by SQL platform

```go
store, err := factory.FromSQLPlatform(
    lock.SQLPlatformPostgreSQL,
    "16.3",
    true,
)
```

Platforms are SQLite, PostgreSQL, MySQL, and MariaDB. SQLite has no advisory
adapter. The version is forwarded where platform-specific construction needs
it.

## Dedicated parsers

The package also exposes parsers for configuration systems that construct
stores directly:

 * `ParseMongoDBStoreDSN`;
 * `ParseSQLStoreDSN`;
 * `ParseMySQLStoreDSN`;
 * `ParseZooKeeperDSN`.

Parsing validates and normalizes configuration but does not connect to an
external service.
