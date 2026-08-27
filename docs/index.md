# Lock Documentation

Lock coordinates exclusive and shared ownership of named resources through
idiomatic Go interfaces, structs, errors, contexts, and durations.

## Core model

The package revolves around four values:

1. A **resource** is an application-defined string such as
   `invoice:INV-1001` or `tenant:42:daily-import`.
2. A [`Key`](api-reference.md#key) carries the resource, owner identity,
   expiration deadline, and storage-specific transferable state.
3. A [`Lock`](api-reference.md#lock) coordinates acquisition, refresh,
   ownership checks, and release for one key.
4. A [`Store`](api-reference.md#store-interfaces) persists ownership and
   decides whether competing acquisition succeeds.

Two keys created for the same resource are different owners. Reusing the same
key preserves ownership, including after a supported serialization round trip.

## Choose a topic

 * [Installation](installation.md) covers requirements and module setup.
 * [Getting started](getting-started.md) walks through exclusive acquisition,
   cleanup, ownership checks, and direct key construction.
 * [Blocking locks](blocking-locks.md) explains contexts, cancellation, native
   blocking stores, and retry-based fallback.
 * [Expiring locks](expiring-locks.md) covers TTL selection, refresh, remaining
   lifetime, and lost-lock handling.
 * [Shared locks](shared-locks.md) covers parallel readers, exclusive writers,
   promotion, demotion, and fallback behavior.
 * [Ownership and transferable keys](serialization.md) explains the real owner
   model and moving a lock between workers or processes.
 * [Available stores](stores.md) compares local and remote store capabilities.
 * [Combined stores](combined-stores.md) covers consensus, unanimity, cleanup,
   and high-availability constraints.
 * [Store factory and DSNs](store-factory.md) lists supported construction and
   parsing paths.
 * [Custom lease backends](custom-backends.md) defines the standard-library-only
   integration boundary for databases and remote services.
 * [Reliability](reliability.md) documents the conditions required for mutual
   exclusion to remain valid.
 * [Errors and logging](errors-and-logging.md) covers sentinel errors, wrapped
   failures, and structured logging.
 * [Concurrency and guarantees](concurrency.md) describes synchronization,
   object ownership, and application responsibilities.
 * [API reference](api-reference.md) summarizes every exported symbol.

## Feature overview

| Feature | API |
| --- | --- |
| Exclusive acquisition | `Lock.Acquire` |
| Shared read acquisition | `Lock.AcquireRead`, `SharedStore` |
| Blocking and cancellation | `Acquire(ctx, true)`, `BlockingStore` |
| Lease renewal | `Lock.Refresh` |
| Owner verification | `Lock.IsAcquired` |
| Remaining TTL | `Lock.RemainingLifetime`, `Lock.Expired` |
| Explicit cleanup | `Lock.Release`, `Lock.Close` |
| Ownership transfer | `NormalizeKey`, `DenormalizeKey` |
| Redundant stores | `CombinedStore`, `ConsensusStrategy` |
| Local process locking | `InMemoryStore` |
| Local OS file locking | `FileStore` |
| Remote integration | `LeaseBackend` and remote store adapters |
| Structured diagnostics | `Lock.SetLogger` |

## Package import

The module path is:

```text
github.com/lemric/lock-go
```

The declared package name is `lock`:

```go
import lock "github.com/lemric/lock-go"
```
