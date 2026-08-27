# Combined Stores and Quorum Strategies

`CombinedStore` coordinates one key across multiple stores. It is useful when a
single remote lock service is not sufficiently available or when an application
needs a stricter multi-store policy.

## Majority consensus

```go
stores := []lock.Store{primary, secondary, tertiary}
store, err := lock.NewCombinedStore(stores, lock.ConsensusStrategy{})
if err != nil {
    return err
}
factory := lock.NewFactory(store)
```

`ConsensusStrategy` succeeds only when more than half of the members succeed.
For three stores, two votes are required; for five stores, three are required.

At least three genuinely independent members are needed to tolerate one member
failure. Two members with majority consensus still require both, so they provide
no single-failure availability.

## Unanimity

```go
store, err := lock.NewCombinedStore(stores, lock.UnanimousStrategy{})
```

`UnanimousStrategy` requires every store to succeed. It is appropriate when
partial ownership is unacceptable and all members are expected to be available.

## Failure and cleanup behavior

Acquisition stops early when the selected strategy can no longer be met. If the
final vote fails, `CombinedStore` attempts to delete the key from every member
to clean up partial ownership and returns `ErrLockConflicted`.

`Delete` is best-effort across all members: it calls every store and returns nil.
This mirrors a distributed cleanup operation where one unavailable member must
not prevent release attempts against the others. Expiring member stores are
strongly recommended so unreachable partial locks eventually expire.

`Exists` returns true when the strategy has enough positive ownership votes.
Backend errors count as failed votes, but remaining members are still queried
while the outcome can be met.

## Refresh and TTL skew

Refresh uses one target deadline and adjusts the TTL passed to each later member
for time already spent on earlier calls. The key is considered refreshed only
if the strategy is met.

Network latency must be small compared with the selected TTL. If refresh takes
most of the lease duration, early members can approach expiration before the
vote completes.

## Shared locks

`CombinedStore` implements `SharedStore`. For a member that supports shared
reads, it calls `SaveRead`; for a regular member, it falls back to exclusive
`Save`. Consequently, the combined lock allows parallel readers only to the
extent permitted by all effective member operations.

## Independence requirements

A quorum is meaningful only when failures are independent. Multiple adapters
that ultimately write to the same database, host, network path, or storage
cluster do not provide the fault isolation implied by their member count.

Use stable membership and the same member ordering/configuration in every
contending process. Changing the set while locks are active can produce
different quorum views.
