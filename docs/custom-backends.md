# Custom Lease Backends

Remote store adapters use one standard-library-only integration interface:

```go
type LeaseBackend interface {
    Acquire(
        ctx context.Context,
        resource string,
        token string,
        mode BackendLockMode,
        ttl time.Duration,
        blocking bool,
    ) error
    Delete(ctx context.Context, resource, token string) error
    Exists(ctx context.Context, resource, token string) (bool, error)
    Refresh(
        ctx context.Context,
        resource string,
        token string,
        ttl time.Duration,
    ) error
}
```

The application can implement this interface with `database/sql`, an existing
Redis client, a vendor SDK, an RPC client, or an internal service. Those client
dependencies stay in the application module, not in `lock-go`.

## Required atomic semantics

### Acquire

`Acquire` must atomically establish ownership when no incompatible owner exists.
It receives:

 * `resource`: the complete storage key selected by the adapter;
 * `token`: an opaque owner token stable for this key and adapter;
 * `mode`: `BackendWrite` or `BackendRead`;
 * `ttl`: zero for no adapter-defined expiration, or a positive lease duration;
 * `blocking`: whether the backend call itself was requested to block.

Return nil when this token owns the requested mode. Repeated acquisition by the
same token must be idempotent. Return `ErrLockConflicted` when another owner
prevents acquisition. Do not implement acquire as a separate read followed by
an unconditional write; that race permits two owners.

The current store adapters perform their own context-aware retry and invoke the
backend non-blockingly. Implementations must therefore make one acquisition
attempt promptly and honor context cancellation around network I/O.

### Delete

Delete only when the stored owner matches `token`. Deleting by resource alone
can release a lock that expired and was subsequently acquired by someone else.

Deleting a missing resource or a resource owned by another token should be
idempotent and must not remove the other owner's lock.

### Exists

Return true only when the current stored owner matches `token` and its lease is
still valid. This is an ownership query, not a resource-existence query.

### Refresh

Extend the lease only when the stored owner matches `token`. The owner check and
deadline update must be atomic. Return `ErrLockConflicted` if ownership was lost.

## Shared modes

Backends used by `RedisStore` or `PostgreSQLStore` must support reader state:

 * multiple distinct read tokens may coexist;
 * a write token excludes other tokens;
 * promotion succeeds only when the requesting token is the sole reader;
 * demotion replaces the writer state with a reader state for the same token;
 * delete removes only the requesting token's reader or writer entry.

Adapters without `SharedStore` support receive only `BackendWrite`.

## Error mapping

Map normal contention and conditional-write failures to `ErrLockConflicted` so
`Lock.Acquire(ctx, false)` can return `false, nil`. Preserve context cancellation
and deadline errors. Return other backend failures with enough context for
diagnostics; `Lock` wraps them in `AcquiringError` or `ReleasingError` where
appropriate.

If a table-backed SQL implementation discovers a missing lock table, return
`ErrTableNotFound`. `SQLStore` can then invoke optional table-creation support.

## Optional capabilities

Some adapters detect additional backend methods by interface assertion:

```go
type mongoTTLIndexCreator interface {
    CreateTTLIndex(context.Context, string, string) error
}

type lockTableCreator interface {
    CreateLockTable(context.Context) error
}
```

SQL automatic creation can also inspect:

```go
type transactionState interface {
    TransactionActive() bool
}

type transactionalDDL interface {
    SupportsTransactionalDDL() bool
}
```

Implement only the capabilities supported by the concrete client.

## Backend checklist

Before production use, test at least:

1. two different tokens cannot acquire the same write resource;
2. the same token can acquire repeatedly;
3. an unrelated token cannot delete or refresh the owner;
4. expiration permits a new owner only after the deadline;
5. stale delete and refresh calls cannot affect the new owner;
6. shared readers and writer promotion follow the required rules;
7. cancellation interrupts blocked network operations;
8. all application instances address the same logical lock namespace.
