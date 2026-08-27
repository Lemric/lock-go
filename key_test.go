package lock

import (
	"errors"
	"testing"
	"time"
)

func TestKeyResourceAndState(t *testing.T) {
	key := NewKey("resource")
	if got := key.String(); got != "resource" {
		t.Fatalf("String() = %q, want resource", got)
	}

	if _, ok := key.State("owner"); ok {
		t.Fatal("new key unexpectedly has owner state")
	}
	key.SetState("owner", "token")
	if got, ok := key.State("owner"); !ok || got != "token" {
		t.Fatalf("State(owner) = (%v, %v), want (token, true)", got, ok)
	}
	key.RemoveState("owner")
	if _, ok := key.State("owner"); ok {
		t.Fatal("RemoveState did not remove owner")
	}
}

func TestKeyLifetimeUsesTheShortestStoreLifetime(t *testing.T) {
	key := NewKey("resource")
	if _, ok := key.RemainingLifetime(); ok {
		t.Fatal("new key must be non-expiring")
	}

	key.ReduceLifetime(time.Hour)
	key.ReduceLifetime(time.Minute)
	remaining, ok := key.RemainingLifetime()
	if !ok || remaining <= 0 || remaining > time.Minute {
		t.Fatalf("RemainingLifetime() = (%v, %v), want a positive duration no greater than one minute", remaining, ok)
	}
	if key.Expired() {
		t.Fatal("key with positive lifetime reported expired")
	}

	key.ReduceLifetime(-time.Nanosecond)
	if !key.Expired() {
		t.Fatal("key with elapsed lifetime did not report expired")
	}
	key.ResetLifetime()
	if key.Expired() {
		t.Fatal("ResetLifetime did not clear expiration")
	}
}

func TestKeyBinaryRoundTripPreservesTransferableStateAndLifetime(t *testing.T) {
	key := NewKey("resource")
	key.SetState("owner", "token")
	key.ReduceLifetime(time.Minute)

	payload, err := key.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary() error = %v", err)
	}
	var copy Key
	if err := copy.UnmarshalBinary(payload); err != nil {
		t.Fatalf("UnmarshalBinary() error = %v", err)
	}

	if copy.String() != key.String() {
		t.Fatalf("copy resource = %q, want %q", copy.String(), key.String())
	}
	if got, ok := copy.State("owner"); !ok || got != "token" {
		t.Fatalf("copy State(owner) = (%v, %v), want (token, true)", got, ok)
	}
	originalTTL, _ := key.RemainingLifetime()
	copyTTL, ok := copy.RemainingLifetime()
	if !ok || copyTTL <= 0 || copyTTL > originalTTL || originalTTL-copyTTL > 100*time.Millisecond {
		t.Fatalf("copy lifetime = %v, original = %v", copyTTL, originalTTL)
	}
}

func TestKeyMarkedUnserializableRejectsTransfer(t *testing.T) {
	key := NewKey("resource")
	key.MarkUnserializable()
	_, err := key.MarshalBinary()
	if !errors.Is(err, ErrUnserializableKey) {
		t.Fatalf("MarshalBinary() error = %v, want ErrUnserializableKey", err)
	}
}

func TestKeyUnmarshalRejectsMalformedPayloadWithoutChangingReceiver(t *testing.T) {
	key := NewKey("safe")
	key.SetState("owner", "token")
	if err := key.UnmarshalBinary([]byte("not a lock key")); err == nil {
		t.Fatal("UnmarshalBinary accepted malformed payload")
	}
	if key.String() != "safe" {
		t.Fatalf("failed unmarshal changed resource to %q", key.String())
	}
	if got, ok := key.State("owner"); !ok || got != "token" {
		t.Fatalf("failed unmarshal changed state to (%v, %v)", got, ok)
	}
}

func TestNormalizeAndDenormalizeKey(t *testing.T) {
	key := NewKey("resource")
	key.SetState("owner", "token")
	key.ReduceLifetime(time.Minute)

	data, err := NormalizeKey(key)
	if err != nil {
		t.Fatalf("NormalizeKey() error = %v", err)
	}
	copy, err := DenormalizeKey(data)
	if err != nil {
		t.Fatalf("DenormalizeKey() error = %v", err)
	}
	if copy == key {
		t.Fatal("DenormalizeKey returned the original pointer")
	}
	if got, ok := copy.State("owner"); !ok || got != "token" {
		t.Fatalf("copy State(owner) = (%v, %v), want (token, true)", got, ok)
	}
}
