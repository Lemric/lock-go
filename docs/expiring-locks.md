# Expiring Locks

Remote locks need a lease so a crashed process cannot hold a resource forever.
The lease duration is the time to live (TTL).

## Create an expiring lock

```go
jobLock := factory.Create("invoice:INV-1001", 30*time.Second, true)

acquired, err := jobLock.Acquire(ctx, false)
if err != nil {
    return err
}
if !acquired {
    return nil
}
defer jobLock.Close()
```

After storage acquisition, `Lock` refreshes the store with the configured TTL.
Stores that support expiration record the resulting deadline in the key.

`CreateDefault` uses `DefaultTTL`, currently five minutes.

## Choose a TTL

A short TTL reduces recovery time after a crash but increases the risk that
another worker acquires the resource while the original task still runs. A long
TTL gives work more time but leaves a crashed worker's resource unavailable for
longer.

Include more than the expected computation time. Also account for remote call
latency, scheduler pauses, garbage collection, deployment pauses, and clock
behavior of the backing service.

## Refresh a lease

For long jobs, refresh before the remaining lifetime becomes unsafe:

```go
for !finished {
    remaining, expiring := jobLock.RemainingLifetime()
    if expiring && remaining <= 5*time.Second {
        if jobLock.Expired() {
            return ErrOwnershipLost
        }
        if err := jobLock.Refresh(0); err != nil {
            return err
        }
    }

    finished = processNextBatch()
}
```

`Refresh(0)` reuses the TTL configured on the lock. Passing a positive duration
refreshes this call with a custom TTL without changing the lock's default:

```go
if err := jobLock.Refresh(10 * time.Minute); err != nil {
    return err
}
```

A non-positive effective TTL returns `ErrInvalidTTL`. Individual stores can
also enforce a minimum; for example, `MemcachedStore` rejects TTL values below
one second, and `SQLStore` uses the same minimum.

## Detect expiration and lost ownership

`Expired` is a local deadline check. `IsAcquired` asks the store whether this
key still owns the resource:

```go
owned, err := jobLock.IsAcquired()
if err != nil {
    return err
}
if !owned {
    return ErrOwnershipLost
}
```

Before committing irreversible work, check `IsAcquired`, not only `Expired`.
The backing store is authoritative and another owner may have acquired the
resource after this key's lease elapsed.

`RemainingLifetime` returns `(duration, true)` for an expiring key and
`(0, false)` when no deadline is known.

## Stores without expiration

`InMemoryStore`, `FileStore`, and `NullStore` accept the store interface's
refresh call as a no-op. Their keys do not gain a meaningful deadline from the
store. Use explicit release and a bounded process lifecycle.

For the full capability comparison, see [Available stores](stores.md).
