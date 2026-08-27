# Concurrency and Behavioral Guarantees

The package synchronizes internal mutable state, but lifecycle ordering and
protected business data remain application responsibilities.

## Store safety

`InMemoryStore`, `FileStore`, `NullStore`, `CombinedStore`, `SQLSchema`, and key
state are safe from internal Go data races when used through their APIs.

Remote store adapters contain immutable configuration after construction and
delegate I/O to `LeaseBackend`. A backend shared by goroutines must be safe for
concurrent calls, as normal Go database and network clients usually are.

`CombinedStore` calls members sequentially within one operation. Different
goroutines can call the same combined store concurrently, so every member must
support concurrent use.

## InMemoryStore sharding

The in-memory implementation hashes resources across independent shards.
Unrelated resources can proceed concurrently unless they happen to share a
shard. Calls for the same resource are serialized under that shard and enforce
writer/reader ownership atomically.

The store does not create goroutines. Exclusive and single-reader common paths
do not allocate per-owner maps; a map is introduced only when multiple readers
coexist.

## Key state

`Key` protects its resource metadata, owner identity, expiration, and state map.
Individual method calls can run concurrently without data races.

Synchronization is shallow. Values passed to `SetState` are not deep-copied or
recursively protected. If a stored slice, map, pointer, or custom object is
mutated concurrently, the application must synchronize it.

Serializing a key while application code mutates objects stored inside it is
unsafe unless those objects provide their own synchronization.

## Lock lifecycle calls

`Lock` synchronizes logger and auto-release bookkeeping, and its key/store are
safe at the data-structure level. It does not make arbitrary overlapping
lifecycle sequences logically atomic.

For example, concurrent `Acquire`, `Refresh`, and `Release` calls on the same
lock can complete in an application-dependent order. Assign one goroutine as
the lifecycle owner or serialize those calls externally. Separate lock objects
with separate keys are the intended model for competing workers.

## Blocking behavior

Blocking acquisition is synchronous. The calling goroutine waits; the package
does not spawn a worker goroutine. Retry-based waits use one ticker for the
operation and stop it before returning.

Cancellation depends on both the local wait loop and the backend honoring the
provided context during I/O.

## Ownership visibility

Store operations form the synchronization boundary for ownership. `Expired`
and `RemainingLifetime` read the key's local deadline. `IsAcquired` queries the
store and is the appropriate check before a protected commit.

Application data protected by a lock is not automatically synchronized in Go
memory. For in-process values, use the lock protocol consistently and ensure
that the storage operation establishes the ordering needed by the application,
or combine it with channels/`sync` primitives. Remote locks coordinate business
operations but are not a substitute for Go's memory model.

## Copies

Do not copy `Key`, `Lock`, `InMemoryStore`, `FileStore`, `CombinedStore`, or
`SQLSchema` values after first use. They contain mutexes or identity-bearing
state. Use pointers returned by constructors.

## Race validation

The repository's concurrency checks can be run with:

```bash
go test -race ./...
```

Backend implementations should add their own race and integration tests,
including concurrent acquire/delete/refresh sequences against the real service.
