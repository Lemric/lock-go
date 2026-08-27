package lock

import "time"

const DefaultTTL = 300 * time.Second

type Factory struct {
	store Store
}

func NewFactory(store Store) *Factory {
	return &Factory{store: store}
}

func (f *Factory) Create(resource string, ttl time.Duration, autoRelease bool) *Lock {
	return f.CreateFromKey(NewKey(resource), ttl, autoRelease)
}

func (f *Factory) CreateDefault(resource string) *Lock {
	return f.Create(resource, DefaultTTL, true)
}

func (f *Factory) CreateFromKey(key *Key, ttl time.Duration, autoRelease bool) *Lock {
	return NewLock(key, f.store, ttl, autoRelease)
}
