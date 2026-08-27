# Blocking Locks

## Non-blocking by default

`Acquire(ctx, false)` attempts acquisition once. A normal ownership conflict is
reported as `false, nil`, which makes contention an ordinary control-flow case:

```go
acquired, err := jobLock.Acquire(ctx, false)
if err != nil {
    return err
}
if !acquired {
    return ErrAlreadyRunning
}
```

## Wait with a context

Pass `true` to wait until the resource becomes available:

```go
ctx, cancel := context.WithTimeout(parent, 5*time.Second)
defer cancel()

acquired, err := jobLock.Acquire(ctx, true)
switch {
case errors.Is(err, context.DeadlineExceeded):
    return ErrLockTimeout
case errors.Is(err, context.Canceled):
    return err
case err != nil:
    return err
case !acquired:
    return ErrAlreadyRunning
}
```

Successful blocking acquisition returns `true, nil`. Cancellation and deadline
errors are returned unchanged so they remain compatible with `errors.Is`.

Passing a nil context is accepted and behaves like `context.Background()`, but
production code should normally pass its request or job context.

## Native wait and retry fallback

The package recognizes two optional capabilities:

```go
type BlockingStore interface {
    Store
    WaitAndSave(context.Context, *Key) error
}

type BlockingSharedStore interface {
    SharedStore
    BlockingStore
    WaitAndSaveRead(context.Context, *Key) error
}
```

If a store implements the appropriate interface, `Lock` delegates the wait to
it. Otherwise `Lock` retries non-blocking acquisition at a short interval until
it succeeds or the context ends. The retry loop uses one ticker and does not
start a goroutine.

`FileStore`, `MySQLStore`, `PostgreSQLStore`, and `SemaphoreStore` expose
blocking methods. Other stores use the generic retry path when called through
`Lock.Acquire(ctx, true)`.

## Shared acquisition fallback

For `AcquireRead(ctx, true)`:

1. a `BlockingSharedStore` receives `WaitAndSaveRead`;
2. a shared store without native blocking is retried through `SaveRead`;
3. a store without shared-lock support falls back to exclusive acquisition.

See [Shared locks](shared-locks.md) for promotion, demotion, and capability
details.

## Operational guidance

Always bound waits initiated by requests, message handlers, or scheduled jobs.
An unbounded background context can wait forever when the current owner has no
TTL and never releases the resource.

Context cancellation stops the local wait. Whether a remote client call can be
interrupted promptly depends on the application's `LeaseBackend`
implementation.
