# Errors and Logging

## Normal contention

For non-blocking acquisition, another owner is not returned as an error:

```go
acquired, err := resourceLock.Acquire(ctx, false)
if err != nil {
    return err
}
if !acquired {
    return ErrAlreadyRunning
}
```

Stores use `ErrLockConflicted` internally. `Lock.Acquire` translates it to
`false, nil` in non-blocking mode. Direct users of `Store.Save` should check it
with `errors.Is`.

## Sentinel errors

| Error | Meaning |
| --- | --- |
| `ErrLockConflicted` | Another owner prevents the requested operation. |
| `ErrLockExpired` | The key expired during acquisition or refresh. |
| `ErrInvalidTTL` | TTL is non-positive or below the store minimum. |
| `ErrUnserializableKey` | The key contains process/session-bound state. |
| `ErrUnsupportedStore` | A DSN, backend kind, driver, or platform is unsupported. |
| `ErrTableNotFound` | A table-backed backend needs lock-table creation. |

Always use `errors.Is`, because adapters and typed errors may wrap sentinels:

```go
if errors.Is(err, lock.ErrInvalidTTL) {
    return fmt.Errorf("lock configuration: %w", err)
}
```

## Typed operation errors

Unexpected acquisition failures are wrapped in `*AcquiringError`. Release
failures are wrapped in `*ReleasingError`. Both contain the resource and support
`Unwrap`:

```go
var acquiring *lock.AcquiringError
if errors.As(err, &acquiring) {
    log.Printf("resource %q failed: %v", acquiring.Resource, acquiring.Err)
}
```

Context cancellation and deadline errors are returned directly from blocking
acquisition, preserving `errors.Is(err, context.Canceled)` and
`errors.Is(err, context.DeadlineExceeded)`.

## Release errors

`Release` first asks the store to delete ownership and then verifies that this
key no longer owns the resource. It returns `ReleasingError` when deletion,
verification, or final ownership state indicates failure.

Do not blindly discard release errors in workflows where a stuck lock delays
subsequent work:

```go
if err := resourceLock.Release(); err != nil {
    return fmt.Errorf("finalize job lock: %w", err)
}
```

## Structured logging

Attach a standard-library `slog.Logger` to a lock:

```go
logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
resourceLock.SetLogger(logger)
```

`Release` logs:

 * debug on successful release;
 * warning when release or verification fails.

Records include the resource attribute. Acquisition errors are returned to the
caller and are not automatically logged, avoiding duplicate logs at multiple
layers.

If resource strings contain customer or business identifiers, configure log
access and retention accordingly.

## NoLock

`NoLock` implements the locker behavior without storage or failure:

```go
var resourceLock lock.SharedLocker = lock.NoLock{}
```

It always reports acquisition and ownership success. Use it only for explicit
feature disabling or tests; it provides no mutual exclusion.
