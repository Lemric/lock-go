# Getting Started

## Create and acquire a lock

A factory binds lock instances to one store:

```go
package main

import (
    "context"
    "fmt"
    "log"

    lock "github.com/lemric/lock-go"
)

func main() {
    factory := lock.NewFactory(lock.NewInMemoryStore())
    jobLock := factory.CreateDefault("reports:daily")

    acquired, err := jobLock.Acquire(context.Background(), false)
    if err != nil {
        log.Fatal(err)
    }
    if !acquired {
        fmt.Println("the daily report is already running")
        return
    }

    defer func() {
        if err := jobLock.Close(); err != nil {
            log.Printf("release report lock: %v", err)
        }
    }()

    fmt.Println("generate the report")
}
```

`CreateDefault` uses `DefaultTTL` (five minutes) and enables automatic release
through `Close`. Stores without expiration support ignore the TTL.

## Explicit lifetime and release policy

Use `Create` to choose both values:

```go
jobLock := factory.Create(
    "reports:monthly",
    45*time.Second,
    false,
)
```

When `autoRelease` is false, `Close` does nothing. Call `Release` explicitly.
This is useful when the key will be transferred to another worker.

Go has no deterministic object destructor. Even with `autoRelease == true`, the
application must call `Close`; normally this is done with `defer` immediately
after successful acquisition.

## Acquisition results

Non-blocking acquisition has three outcomes:

| Result | Meaning |
| --- | --- |
| `true, nil` | This key owns the resource. |
| `false, nil` | Another owner currently holds the resource. |
| `false, err` | Acquisition failed for another reason. |

It is safe to call `Acquire` repeatedly on the same lock. The same key is the
same owner, so an already-owned lock remains acquired.

## Check ownership

`IsAcquired` asks whether this key still owns the resource:

```go
owned, err := jobLock.IsAcquired()
if err != nil {
    return err
}
if !owned {
    return errors.New("lock ownership was lost")
}
```

It does **not** answer whether any other owner holds the resource. To discover
that, attempt a non-blocking `Acquire` with a different lock.

## Always release after success

Prefer a cleanup path that runs for errors and early returns:

```go
acquired, err := jobLock.Acquire(ctx, false)
if err != nil {
    return err
}
if !acquired {
    return nil
}
defer jobLock.Release()

return performJob(ctx)
```

If release failures matter to the transaction boundary, do not discard the
error. Use a named return error or explicit finalization step.

## Build from an existing key

The key is the real ownership carrier:

```go
key := lock.NewKey("reports:daily")
first := factory.CreateFromKey(key, 30*time.Second, false)
second := factory.CreateFromKey(key, 30*time.Second, false)
```

`first` and `second` share ownership because they share `key`. Two calls to
`factory.Create("reports:daily", ...)` create different keys and therefore
different owners.

Continue with [Blocking locks](blocking-locks.md), [Expiring locks](expiring-locks.md),
or [Shared locks](shared-locks.md).
