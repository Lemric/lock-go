package lock

import (
	"context"
	"testing"
	"time"
)

func TestFactoryCreateUsesIndependentKeysForSameResource(t *testing.T) {
	store := &recordingStore{}
	factory := NewFactory(store)
	first := factory.Create("resource", time.Second, true)
	second := factory.Create("resource", time.Second, true)

	if acquired, err := first.Acquire(context.Background(), false); err != nil || !acquired {
		t.Fatalf("first Acquire() = (%v, %v)", acquired, err)
	}
	if acquired, err := second.Acquire(context.Background(), false); err != nil || !acquired {
		t.Fatalf("second Acquire() = (%v, %v)", acquired, err)
	}
	var saved []*Key
	for _, call := range store.calls {
		if call.operation == "save" {
			saved = append(saved, call.key)
		}
	}
	if len(saved) != 2 || saved[0] == saved[1] {
		t.Fatalf("saved keys = %v, want two distinct pointers", saved)
	}
}

func TestFactoryCreateFromKeySharesKeyState(t *testing.T) {
	store := &recordingStore{}
	factory := NewFactory(store)
	key := NewKey("resource")
	first := factory.CreateFromKey(key, time.Second, true)
	second := factory.CreateFromKey(key, time.Second, true)

	if acquired, err := first.Acquire(context.Background(), false); err != nil || !acquired {
		t.Fatalf("first Acquire() = (%v, %v)", acquired, err)
	}
	if acquired, err := second.Acquire(context.Background(), false); err != nil || !acquired {
		t.Fatalf("second Acquire() = (%v, %v)", acquired, err)
	}
	for _, call := range store.calls {
		if call.operation == "save" && call.key != key {
			t.Fatalf("Save() key = %p, want original %p", call.key, key)
		}
	}
}

func TestFactoryCreateDefaultUsesCompatibleDefaults(t *testing.T) {
	store := &recordingStore{}
	factory := NewFactory(store)
	lock := factory.CreateDefault("resource")
	if acquired, err := lock.Acquire(context.Background(), false); err != nil || !acquired {
		t.Fatalf("Acquire() = (%v, %v)", acquired, err)
	}
	call := store.lastCall("put_off_expiration")
	if call == nil || call.ttl != 300*time.Second {
		t.Fatalf("default PutOffExpiration call = %+v, want 300s", call)
	}
}
