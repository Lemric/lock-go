# Shared Locks

Shared locks implement readers-writer semantics:

 * multiple owners may hold read locks for the same resource;
 * a write lock requires exclusive ownership;
 * a writer prevents new readers owned by other keys.

## Acquire a read lock

```go
reader := factory.CreateDefault("catalog:products")

acquired, err := reader.AcquireRead(ctx, false)
if err != nil {
    return err
}
if !acquired {
    return ErrCatalogBusy
}
defer reader.Close()

return readCatalog()
```

Pass `true` to `AcquireRead` for blocking behavior. Context cancellation follows
the same rules as exclusive acquisition.

## Acquire a write lock

Use `Acquire` for writers:

```go
writer := factory.CreateDefault("catalog:products")
acquired, err := writer.Acquire(ctx, false)
```

The write attempt returns `false, nil` while another key owns either a read or a
write lock.

## Promotion and demotion

Calling `Acquire` on a key that owns the only read lock promotes it to a write
lock:

```go
acquired, err := itemLock.AcquireRead(ctx, true)
if err != nil || !acquired {
    return err
}

if shouldUpdate() {
    acquired, err = itemLock.Acquire(ctx, true)
    if err != nil || !acquired {
        return err
    }
    updateItem()
}
```

Promotion cannot succeed while a different owner still holds a read lock. In
blocking mode it waits until promotion becomes possible or the context ends.

Calling `AcquireRead` on a key that owns a write lock demotes it to a read lock.

## Capability fallback

Shared behavior is available when a store implements `SharedStore`:

```go
type SharedStore interface {
    Store
    SaveRead(*Key) error
}
```

If the configured store does not implement that interface, `AcquireRead` falls
back to exclusive `Acquire`. Application correctness is preserved, but readers
cannot run concurrently.

Current shared stores are `InMemoryStore`, `FileStore`, `RedisStore`,
`PostgreSQLStore`, `NullStore`, and `CombinedStore`. A combined store uses shared
acquisition for capable members and exclusive acquisition for other members.

## Fairness

Reader-versus-writer priority is a property of the selected store or remote
backend. The common interfaces guarantee ownership rules, not global fairness
or starvation freedom. If strict queue ordering is required, implement it in
the `LeaseBackend` or at the job scheduler boundary.
