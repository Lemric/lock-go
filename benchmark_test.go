package lock

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

const (
	benchDocumentCorpusSize = 65_536
	benchStateFieldCount    = 12
)

var (
	benchBenchmarkPayload []byte
	benchBenchmarkKey     *Key
)

// BenchmarkLockLifecycle measures the complete lock path used while
// processing independent business documents: build a key, acquire it,
// verify ownership, and release it.
func BenchmarkLockLifecycle(b *testing.B) {
	resources := benchDocumentResources(benchDocumentCorpusSize)
	store := NewInMemoryStore()
	b.ReportAllocs()
	b.ResetTimer()
	b.ReportMetric(float64(len(resources)), "resources")

	for i := 0; i < b.N; i++ {
		lock := NewLock(NewKey(resources[i%len(resources)]), store, 0, true)
		acquired, err := lock.Acquire(context.Background(), false)
		if err != nil || !acquired {
			b.Fatalf("Acquire() = (%v, %v)", acquired, err)
		}
		owned, err := lock.IsAcquired()
		if err != nil || !owned {
			b.Fatalf("IsAcquired() = (%v, %v)", owned, err)
		}
		if err := lock.Release(); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkParallelIndependentDocuments models application servers
// locking unrelated FI/MM/SD documents. The corpus is larger than the active
// goroutine set so the benchmark measures synchronization rather than
// artificial collisions caused by a tiny resource pool.
func BenchmarkParallelIndependentDocuments(b *testing.B) {
	for _, parallelism := range []int{1, 4, 16} {
		b.Run(fmt.Sprintf("parallelism_per_P=%d", parallelism), func(b *testing.B) {
			resources := benchDocumentResources(benchDocumentCorpusSize)
			store := NewInMemoryStore()
			var workerSequence atomic.Uint64
			var failures atomic.Uint64
			b.SetParallelism(parallelism)
			b.ReportAllocs()
			b.ResetTimer()
			b.ReportMetric(float64(runtime.GOMAXPROCS(0)*parallelism), "goroutines")
			b.ReportMetric(float64(len(resources)), "resources")

			b.RunParallel(func(pb *testing.PB) {
				// Give every worker a stable, distinct document. Cycling a global
				// operation counter through a finite corpus eventually reused a
				// document while a preempted worker still held its lock, turning a
				// valid lock conflict into a false benchmark failure.
				worker := workerSequence.Add(1) - 1
				resource := resources[worker%uint64(len(resources))]
				for pb.Next() {
					key := NewKey(resource)
					if err := store.Save(key); err != nil {
						failures.Add(1)
						continue
					}
					if err := store.Delete(key); err != nil {
						failures.Add(1)
					}
				}
			})
			if got := failures.Load(); got != 0 {
				b.Fatalf("unexpected storage failures: %d", got)
			}
		})
	}
}

// BenchmarkHotDocumentContention represents many workers attempting to
// update the same accounting document or inventory object. Conflicts are an
// expected result and are exposed as an additional benchmark metric.
func BenchmarkHotDocumentContention(b *testing.B) {
	for _, parallelism := range []int{1, 4, 16} {
		b.Run(fmt.Sprintf("parallelism_per_P=%d", parallelism), func(b *testing.B) {
			store := NewInMemoryStore()
			const resource = ":PRD:100:BKPF:2026:1900000001"
			var conflicts atomic.Uint64
			var unexpected atomic.Uint64
			b.SetParallelism(parallelism)
			b.ReportAllocs()
			b.ResetTimer()
			b.ReportMetric(float64(runtime.GOMAXPROCS(0)*parallelism), "goroutines")

			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					key := NewKey(resource)
					err := store.Save(key)
					switch {
					case err == nil:
						if deleteErr := store.Delete(key); deleteErr != nil {
							unexpected.Add(1)
						}
					case errors.Is(err, ErrLockConflicted):
						conflicts.Add(1)
					default:
						unexpected.Add(1)
					}
				}
			})
			if got := unexpected.Load(); got != 0 {
				b.Fatalf("unexpected storage failures: %d", got)
			}
			b.ReportMetric(float64(conflicts.Load())/float64(b.N), "conflicts/op")
		})
	}
}

// BenchmarkSharedReadHotDocument models read-heavy reporting and status
// checks where multiple workers hold shared locks on one business object.
func BenchmarkSharedReadHotDocument(b *testing.B) {
	for _, parallelism := range []int{1, 4, 16} {
		b.Run(fmt.Sprintf("parallelism_per_P=%d", parallelism), func(b *testing.B) {
			store := NewInMemoryStore()
			const resource = ":PRD:100:MARA:000000000000471100"
			var failures atomic.Uint64
			b.SetParallelism(parallelism)
			b.ReportAllocs()
			b.ResetTimer()
			b.ReportMetric(float64(runtime.GOMAXPROCS(0)*parallelism), "goroutines")

			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					key := NewKey(resource)
					if err := store.SaveRead(key); err != nil {
						failures.Add(1)
						continue
					}
					if err := store.Delete(key); err != nil {
						failures.Add(1)
					}
				}
			})
			if got := failures.Load(); got != 0 {
				b.Fatalf("unexpected storage failures: %d", got)
			}
		})
	}
}

// BenchmarkCombinedStoreQuorum measures the cost of redundant lock writes
// to the three- and five-member layouts commonly used for high availability.
func BenchmarkCombinedStoreQuorum(b *testing.B) {
	for _, members := range []int{3, 5} {
		b.Run(fmt.Sprintf("members=%d", members), func(b *testing.B) {
			stores := make([]Store, members)
			for i := range stores {
				stores[i] = NewInMemoryStore()
			}
			store, err := NewCombinedStore(stores, ConsensusStrategy{})
			if err != nil {
				b.Fatal(err)
			}
			resources := benchDocumentResources(benchDocumentCorpusSize)
			b.ReportAllocs()
			b.ResetTimer()
			b.ReportMetric(float64(members), "members")
			b.ReportMetric(float64(len(resources)), "resources")

			for i := 0; i < b.N; i++ {
				key := NewKey(resources[i%len(resources)])
				if err := store.Save(key); err != nil {
					b.Fatal(err)
				}
				if err := store.Delete(key); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkRemoteLeaseLifecycle isolates the overhead of the remote-store
// adapter. The in-process lease backend deliberately excludes network latency;
// production client latency can therefore be compared with this baseline.
func BenchmarkRemoteLeaseLifecycle(b *testing.B) {
	backend := newMemoryLeaseBackend()
	store, err := NewRedisStore(backend, 30*time.Second)
	if err != nil {
		b.Fatal(err)
	}
	resources := benchDocumentResources(benchDocumentCorpusSize)
	b.ReportAllocs()
	b.ResetTimer()
	b.ReportMetric(float64(len(resources)), "resources")

	for i := 0; i < b.N; i++ {
		key := NewKey(resources[i%len(resources)])
		if err := store.Save(key); err != nil {
			b.Fatal(err)
		}
		if err := store.PutOffExpiration(key, 30*time.Second); err != nil {
			b.Fatal(err)
		}
		if err := store.Delete(key); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkKeySerialization(b *testing.B) {
	key := benchTransferableKey()
	payload, err := NormalizeKey(key)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("normalize", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload)))
		b.ReportMetric(benchStateFieldCount, "state_fields")
		for i := 0; i < b.N; i++ {
			encoded, encodeErr := NormalizeKey(key)
			if encodeErr != nil {
				b.Fatal(encodeErr)
			}
			benchBenchmarkPayload = encoded
		}
	})

	b.Run("denormalize", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(payload)))
		b.ReportMetric(benchStateFieldCount, "state_fields")
		for i := 0; i < b.N; i++ {
			decoded, decodeErr := DenormalizeKey(payload)
			if decodeErr != nil {
				b.Fatal(decodeErr)
			}
			benchBenchmarkKey = decoded
		}
	})
}

// BenchmarkFileLockLifecycle includes filesystem and kernel flock costs.
func BenchmarkFileLockLifecycle(b *testing.B) {
	store, err := NewFileStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	resources := benchDocumentResources(4_096)
	b.ReportAllocs()
	b.ResetTimer()
	b.ReportMetric(float64(len(resources)), "resources")

	for i := 0; i < b.N; i++ {
		key := NewKey(resources[i%len(resources)])
		if err := store.Save(key); err != nil {
			b.Fatal(err)
		}
		if err := store.Delete(key); err != nil {
			b.Fatal(err)
		}
	}
}

func benchDocumentResources(count int) []string {
	resources := make([]string, count)
	for i := range resources {
		switch i % 4 {
		case 0:
			resources[i] = fmt.Sprintf(":PRD:100:BKPF:2026:%010d", 1_900_000_000+i)
		case 1:
			resources[i] = fmt.Sprintf(":PRD:100:EKKO:%010d", 45_000_000+i)
		case 2:
			resources[i] = fmt.Sprintf(":PRD:100:VBAK:%010d", 8_000_000+i)
		default:
			resources[i] = fmt.Sprintf(":PRD:100:MARA:%018d", 471_100+i)
		}
	}
	return resources
}

func benchTransferableKey() *Key {
	key := NewKey("BENCH:PRD:100:BKPF:2026:1900000001")
	for i := range benchStateFieldCount {
		key.SetState(fmt.Sprintf("bench.context.%02d", i), fmt.Sprintf("value-%02d", i))
	}
	key.ReduceLifetime(10 * time.Minute)
	return key
}
