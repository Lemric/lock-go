# Reliability

Mutual exclusion is guaranteed only when every contender observes the same
atomic lock state and respects ownership tokens. The package cannot compensate
for a split storage namespace, a non-atomic backend, or work continuing after a
lease has been lost.

## Resource naming

Every participant must construct the same resource string for the same logical
object. Include tenant, environment, and object type where necessary:

```go
resource := fmt.Sprintf(
    "%s:%s:invoice:%s",
    environment,
    tenantID,
    invoiceID,
)
```

Avoid ambiguous concatenation. `tenant:12:invoice:34` is safer than `1234`.
Resource names are application data; do not put secrets in them if the backend,
logs, or lock directory exposes names.

## Owner tokens

Remote adapters use an opaque token associated with the `Key`. Delete, exists,
and refresh operations include that token so a stale owner cannot affect a lock
that expired and was reacquired by someone else.

A backend must compare tokens atomically. Checking the token in one request and
mutating the lock in another introduces a race.

## Remote namespace

All processes competing for a resource must address the same logical backend
namespace. Round-robin routing across independent stores, inconsistent database
selection, different Redis prefixes, or per-pod local databases allow multiple
owners.

Failover is safe only when the failover system presents one linearizable lock
state. Replication lag can expose an old or missing lock on a promoted replica.

## Expiration and fencing

A TTL prevents indefinite deadlock after failure, but it does not stop the old
worker from continuing after expiration. If an operation can outlive its lease:

1. refresh well before the deadline;
2. check `IsAcquired` before committing;
3. keep each unverified work unit shorter than the remaining safe lifetime;
4. consider a backend-specific fencing token when protected writes require a
   strict guarantee against paused former owners.

The generic API provides owner tokens but not a monotonically increasing
fencing number. Applications that need fencing must add it to their storage
protocol.

## Time and TTL

Lease safety depends on the time source used by the backend. Prefer a single
server-side clock for acquisition and expiration. Sudden wall-clock changes can
make leases expire earlier or later when a backend stores absolute timestamps.

Include acquisition and refresh latency in TTL calculations. A five-second TTL
is unsafe when a degraded network call can take several seconds.

## FileStore

`FileStore` is reliable only when every process uses the same physical directory
and the filesystem implements `flock` correctly. Requirements include:

 * the same absolute path in every process;
 * no split local volumes across containers or hosts;
 * stable mount and symlink targets during deployment;
 * no unsupported NFS locking mode;
 * permissions that allow every participant to open the lock files.

Use a remote backend for multi-host deployments unless a shared filesystem's
locking guarantees are explicitly understood and tested.

## InMemoryStore

An `InMemoryStore` coordinates only callers sharing that exact store instance.
Constructing one store per request or per service object creates independent lock
namespaces. Keep a long-lived shared store in the application's dependency
graph.

It does not coordinate processes and loses all state when the process exits.

## CombinedStore

Quorum reliability requires independent members and consistent membership.
Three adapters pointing to one database do not create a three-node fault domain.

Partial acquisition and cleanup are unavoidable failure modes. Use expiring
members where possible so an unreachable partial lock eventually clears. See
[Combined stores](combined-stores.md) for voting behavior.

## Release discipline

Call `Release` or `Close` on every successful path. Go has no deterministic
destructor, so dropping the last pointer does not invoke lock cleanup.

For irreversible workflows, handle release errors instead of discarding them.
A deferred cleanup function can combine the work error and release error using
the application's normal error policy.
