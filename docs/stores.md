# Available Stores

Stores decide where ownership lives and which lock capabilities are available.
Choose the scope first: process-local, host-local, or remote.

## Capability matrix

| Store | Scope | Blocking | Expiring | Shared reads | Key transfer |
| --- | --- | --- | --- | --- | --- |
| `InMemoryStore` | one store instance/process | retry | no | yes | process only |
| `FileStore` | one physical filesystem | native | no | yes | no |
| `NullStore` | none | immediate | no | yes | meaningless |
| `RedisStore` | backend-defined remote | retry | yes | yes | yes |
| `MemcachedStore` | backend-defined remote | retry | yes, minimum 1s | no | yes |
| `MongoDBStore` | backend-defined remote | retry | yes | no | yes |
| `SQLStore` | backend-defined remote | retry | yes, minimum 1s | no | yes |
| `MySQLStore` | backend-defined advisory | native API | backend-defined | no | yes in this Go adapter |
| `PostgreSQLStore` | backend-defined advisory | native API | backend-defined | yes | yes in this Go adapter |
| `SemaphoreStore` | backend-defined session/project | native API | no default TTL | no | no |
| `ZooKeeperStore` | backend-defined session/root | retry | no default TTL | no | no |
| `DynamoDBStore` | backend-defined remote | retry | yes | no | yes |
| `CombinedStore` | all member scopes | retry | members | member-dependent | members |

"Retry" means `Lock` provides blocking behavior by retrying non-blocking store
operations. "Native API" means the store implements `BlockingStore`; the Go
adapter currently performs a context-aware retry around its `LeaseBackend`.

Remote capability ultimately depends on the supplied `LeaseBackend`. The
adapter defines lock semantics and TTL validation; the backend performs the
actual atomic operation.

## InMemoryStore

```go
store := lock.NewInMemoryStore()
```

Use it for goroutines that share the same store instance, unit tests, and
single-process services. Each `InMemoryStore` has an independent namespace; two
separately constructed stores do not see each other's locks.

The implementation is concurrency-safe and sharded. It supports exclusive
locks, multiple readers, promotion, and demotion. It does not protect multiple
processes or hosts and has no TTL cleanup.

DSN: `in-memory`.

## FileStore

```go
store, err := lock.NewFileStore("/var/run/my-service/locks")
```

`FileStore` uses OS `flock` operations. All participants must use the same
physical filesystem and resolve the same absolute directory. The constructor
creates the directory when necessary. An empty directory selects the operating
system temporary directory.

It supports exclusive and shared locks plus context-aware waiting. It does not
support TTL, and acquired keys cannot be serialized because ownership includes
an open file descriptor.

Avoid filesystems whose locking behavior is missing or unreliable, including
some NFS configurations. Container-local directories do not coordinate
different nodes.

DSNs: `flock` and `flock:///absolute/path`.

## NullStore

```go
store := lock.NewNullStore()
```

`NullStore` accepts writes but never reports ownership. It is useful for
disabling locking in tests or configuration branches. It must not be used when
mutual exclusion is required.

DSN: `null`.

## RedisStore

```go
store, err := lock.NewRedisStore(backend, 30*time.Second)
```

Redis semantics include expiring exclusive locks and shared reads. The backend
must make acquisition, owner comparison, refresh, and delete atomic from the
perspective of competing clients.

All contenders for a resource must reach the same logical Redis lock namespace.
A load balancer or failover setup that can route independent lock state to
different servers breaks mutual exclusion.

## MemcachedStore

```go
store, err := lock.NewMemcachedStore(backend, 30*time.Second)
```

Memcached locks require a TTL of at least one second. Do not place independent
Memcached servers behind round-robin routing for the same lock namespace.
Eviction can remove a live lock early, so use this store only when that failure
model is acceptable.

## MongoDBStore

```go
options := lock.MongoDBOptions{
    Database:   "application",
    Collection: "locks",
    DefaultTTL: 30 * time.Second,
}
store, err := lock.NewMongoDBStore(backend, options)
```

Database and collection are required. A zero default TTL selects five minutes.
If the backend implements the optional `CreateTTLIndex` method expected by the
adapter, call:

```go
err := store.CreateTTLIndex(ctx)
```

`ParseMongoDBStoreDSN` extracts the database and `collection` query option while
preserving unrelated URI options.

## SQLStore

```go
store, err := lock.NewSQLStore(backend, lock.SQLStoreOptions{
    Dialect:    "postgresql",
    DefaultTTL: 30 * time.Second,
})
```

`SQLStore` models table-backed expiring locks. TTL must be at least one second.
If acquisition returns `ErrTableNotFound`, the adapter asks a capable backend to
create the table and retries, subject to transactional-DDL constraints.

`ConfigureSchema` can add the expected `lock_keys` table definition to
`SQLSchema` when the lock table shares the application's database:

```go
schema := lock.NewSQLSchema()
store.ConfigureSchema(schema, func() bool { return true })
```

Supported parsed dialect families are SQLite, PostgreSQL, MySQL, Oracle, and SQL
Server.

## MySQLStore and PostgreSQLStore

These adapters model database advisory locks:

```go
mysqlStore, err := lock.NewMySQLStore(backend, lock.MySQLStoreOptions{
    Driver:    "mysql",
    ErrorMode: lock.SQLErrorModeException,
})

postgresStore, err := lock.NewPostgreSQLStore(
    backend,
    lock.PostgreSQLStoreOptions{Driver: "pgsql"},
)
```

MySQL requires a recognized MySQL driver and exception-style error handling.
PostgreSQL supports exclusive and shared advisory semantics. The actual session
affinity and connection behavior belong to the backend implementation.

## SemaphoreStore

```go
store, err := lock.NewSemaphoreStore("my-project", backend)
```

The project ID prefixes resources so applications sharing the same backend can
avoid collisions. Acquired semaphore keys are not serializable. The backend
must preserve the session or kernel ownership rules represented by the
semaphore.

DSNs: `semaphore` and `semaphore://project-id`.

## ZooKeeperStore

```go
store, err := lock.NewZooKeeperStore(backend, "/my-service/locks")
```

The root prefixes resources. Acquired keys are not serializable because the
model assumes session-bound ownership. `ParseZooKeeperDSN` parses a server list
and root path for application setup.

## DynamoDBStore

```go
store, err := lock.NewDynamoDBStore(backend, 30*time.Second)
```

A zero TTL selects five minutes. The backend is responsible for conditional
writes, consistent owner checks, TTL representation, and table provisioning.

## CombinedStore

`CombinedStore` writes the same key to multiple stores and evaluates a strategy.
See [Combined stores and quorum strategies](combined-stores.md).
