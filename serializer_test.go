package lock

import (
	"errors"
	"testing"
	"time"
)

func TestLockKeyNormalizerNormalizeAndDenormalize(t *testing.T) {
	key := NewKey(t.Name())
	key.ReduceLifetime(time.Second)
	key.SetState("foo", "bar")
	data, err := NormalizeKey(key)
	if err != nil {
		t.Fatalf("NormalizeKey() error = %v", err)
	}
	copy, err := DenormalizeKey(data)
	if err != nil {
		t.Fatalf("DenormalizeKey() error = %v", err)
	}
	if got, ok := copy.State("foo"); !ok || got != "bar" {
		t.Fatalf("copy State(foo) = (%v, %v), want (bar, true)", got, ok)
	}
	wantTTL, _ := key.RemainingLifetime()
	gotTTL, ok := copy.RemainingLifetime()
	if !ok || gotTTL <= 0 || wantTTL-gotTTL > time.Millisecond {
		t.Fatalf("copy lifetime = %v, original lifetime = %v", gotTTL, wantTTL)
	}
}

func TestLockKeyNormalizerNormalizingUnserializableLockThrows(t *testing.T) {
	key := NewKey(t.Name())
	key.MarkUnserializable()
	_, err := NormalizeKey(key)
	if !errors.Is(err, ErrUnserializableKey) {
		t.Fatalf("NormalizeKey() error = %v, want ErrUnserializableKey", err)
	}
}

func TestLockKeyNormalizerContractMethodsOneToOne(t *testing.T) {
	t.Run("testNormalizeAndDenormalize", TestLockKeyNormalizerNormalizeAndDenormalize)
	t.Run("testNormalizingUnserializableLockThrows", TestLockKeyNormalizerNormalizingUnserializableLockThrows)
}
