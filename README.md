Lock
====

Lock provides exclusive and shared locks for synchronizing access to resources
inside one Go process or across services.

The package includes non-blocking and blocking acquisition, expiring locks,
ownership checks, transferable keys, shared read locks, quorum stores, local
file locks, and semantic adapters for common remote lock systems. It uses only
the Go standard library and keeps storage clients behind the `LeaseBackend`
interface.

Installation
------------

The package requires Go 1.26 or newer.

```bash
go get github.com/lemric/lock-go
```

Quick Start
-----------

```go
package main

import (
    "context"
    "fmt"
    "log"

    lock "github.com/lemric/lock-go"
)

func main() {
    store := lock.NewInMemoryStore()
    factory := lock.NewFactory(store)
    invoiceLock := factory.CreateDefault("invoice:INV-1001")

    acquired, err := invoiceLock.Acquire(context.Background(), false)
    if err != nil {
        log.Fatal(err)
    }
    if !acquired {
        fmt.Println("invoice is already being processed")
        return
    }
    defer func() {
        if err := invoiceLock.Close(); err != nil {
            log.Printf("release invoice lock: %v", err)
        }
    }()

    fmt.Println("processing invoice INV-1001")
}
```

The resource string identifies what is protected. Two independently created
locks for the same resource have different owners, so only one can acquire an
exclusive lock at a time. Calling `Acquire` again on the same lock is
idempotent.

The second `Acquire` argument selects blocking behavior. `false` returns
immediately with `acquired == false` when another owner holds the resource;
`true` waits until acquisition succeeds or the context is canceled.

Go has no deterministic destructors. `autoRelease` therefore takes effect when
the application explicitly calls `Close`; use `defer lock.Close()` or call
`Release` directly.

Documentation
-------------

 * [Documentation index](docs/index.md)
 * [Installation](docs/installation.md)
 * [Getting started](docs/getting-started.md)
 * [Blocking locks](docs/blocking-locks.md)
 * [Expiring locks](docs/expiring-locks.md)
 * [Shared locks](docs/shared-locks.md)
 * [Ownership and transferable keys](docs/serialization.md)
 * [Available stores](docs/stores.md)
 * [Combined stores and quorum strategies](docs/combined-stores.md)
 * [Store factory and DSNs](docs/store-factory.md)
 * [Custom lease backends](docs/custom-backends.md)
 * [Reliability](docs/reliability.md)
 * [Errors and logging](docs/errors-and-logging.md)
 * [Concurrency and guarantees](docs/concurrency.md)
 * [API reference](docs/api-reference.md)

Testing
-------

```bash
go test ./...
go test -race ./...
go vet ./...
```

License
-------

This package is released under the [MIT License](LICENSE).
