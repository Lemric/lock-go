# Installation

## Requirements

Lock requires Go 1.26 or newer. It has no third-party module dependencies.

Add it to a module with:

```bash
go get github.com/lemric/lock-go
```

Then import the package:

```go
import lock "github.com/lemric/lock-go"
```

## Choosing the first store

For synchronization inside one process, start with `InMemoryStore`:

```go
store := lock.NewInMemoryStore()
factory := lock.NewFactory(store)
```

For coordination among processes on one machine, use a shared local directory:

```go
store, err := lock.NewFileStore("/var/run/my-service/locks")
if err != nil {
    return err
}
factory := lock.NewFactory(store)
```

For Redis, SQL, MongoDB, Memcached, DynamoDB, ZooKeeper, or advisory database
locks, provide a `LeaseBackend` implemented using the client already selected by
your application:

```go
backend := newApplicationLeaseBackend()
store, err := lock.NewRedisStore(backend, 30*time.Second)
```

The package intentionally does not import database drivers or vendor SDKs. See
[Custom lease backends](custom-backends.md) for the integration contract.

## Version policy

Use Go modules to pin the version used by an application. The public Go API is
the compatibility boundary. Serialized key payloads should be treated as
short-lived transfer messages rather than permanent archival data.

## Next step

Continue with [Getting started](getting-started.md), then select a production
store using the [store capability table](stores.md#capability-matrix).
