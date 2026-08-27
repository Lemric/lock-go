# Ownership and Transferable Keys

## The key is the owner

The `Key`, not the resource string or Go pointer to `Lock`, carries ownership.
Two independently created keys for the same resource compete with each other:

```go
first := lock.NewKey("taxonomy:refresh")
second := lock.NewKey("taxonomy:refresh")
```

Two locks created from `first` share ownership:

```go
producerLock := factory.CreateFromKey(first, 5*time.Minute, false)
workerLock := factory.CreateFromKey(first, 5*time.Minute, false)
```

`IsAcquired` answers whether that particular key owns the resource. It is not a
global "is this resource busy?" query.

## Transfer ownership state

Serializable keys can move through a queue or IPC channel:

```go
key := lock.NewKey("taxonomy:article:42")
producerLock := factory.CreateFromKey(key, 5*time.Minute, false)

acquired, err := producerLock.Acquire(ctx, true)
if err != nil || !acquired {
    return err
}

payload, err := lock.NormalizeKey(key)
if err != nil {
    _ = producerLock.Release()
    return err
}

if err := queue.Publish(payload); err != nil {
    _ = producerLock.Release()
    return err
}
```

The receiving worker restores the same owner:

```go
key, err := lock.DenormalizeKey(payload)
if err != nil {
    return err
}

workerLock := factory.CreateFromKey(key, 5*time.Minute, false)
owned, err := workerLock.IsAcquired()
if err != nil || !owned {
    return ErrOwnershipLost
}
defer workerLock.Release()
```

Set `autoRelease` to false on the sending lock. Calling `Close` before the
worker receives the key would release ownership.

## Binary API

`Key` implements binary marshaling methods:

```go
payload, err := key.MarshalBinary()

var restored lock.Key
err = restored.UnmarshalBinary(payload)
```

`NormalizeKey`, `DenormalizeKey`, and `DecodeKey` are convenience entry points.
Malformed data is rejected. `UnmarshalBinary` decodes before changing its
receiver, so a failed decode leaves the original key intact.

The decoder accepts the current compact format, the earlier Go `gob` wire
format, and a supported legacy object resource representation. Treat payloads
as short-lived ownership handoffs; do not use them as permanent business
records.

## Application state

`SetState`, `State`, and `RemoveState` let store integrations attach
transferable state. Common scalar Go values, byte slices, string slices,
`time.Time`, and `time.Duration` have optimized encoding. Other values use a
standard-library `gob` fallback and must satisfy its encoding rules.

Storage integrations should use stable, namespaced state keys to avoid
collisions.

## Unserializable stores

Some lock mechanisms are bound to a live OS handle or session. After a key is
acquired through `FileStore`, `SemaphoreStore`, or `ZooKeeperStore`, attempting
to serialize it returns `ErrUnserializableKey`.

`InMemoryStore` does not mark a key unserializable, but the store itself exists
only inside one process. Moving its key to another process does not move the
in-memory lock table.

With `CombinedStore`, every member must be compatible with the intended
handoff. A member that marks the key unserializable makes the combined key
unserializable as well.
