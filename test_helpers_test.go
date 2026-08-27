package lock

import (
	"context"
	"sync"
	"time"
)

// recordingStore is a test double for the smallest store contract. Optional
// capabilities such as shared and natively blocking acquisition are supplied
// by the wrapper types below so tests can verify capability detection.
type recordingStore struct {
	mu sync.Mutex

	saveFn             func(*Key) error
	deleteFn           func(*Key) error
	existsFn           func(*Key) (bool, error)
	putOffExpirationFn func(*Key, time.Duration) error

	calls []*storeCall
}

type storeCall struct {
	operation string
	key       *Key
	ttl       time.Duration
}

func (s *recordingStore) Save(key *Key) error {
	s.record("save", key, 0)
	if s.saveFn != nil {
		return s.saveFn(key)
	}
	return nil
}

func (s *recordingStore) Delete(key *Key) error {
	s.record("delete", key, 0)
	if s.deleteFn != nil {
		return s.deleteFn(key)
	}
	return nil
}

func (s *recordingStore) Exists(key *Key) (bool, error) {
	s.record("exists", key, 0)
	if s.existsFn != nil {
		return s.existsFn(key)
	}
	return false, nil
}

func (s *recordingStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	s.record("put_off_expiration", key, ttl)
	if s.putOffExpirationFn != nil {
		return s.putOffExpirationFn(key, ttl)
	}
	return nil
}

func (s *recordingStore) record(operation string, key *Key, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, &storeCall{operation: operation, key: key, ttl: ttl})
}

func (s *recordingStore) callCount(operation string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	var count int
	for _, call := range s.calls {
		if call.operation == operation {
			count++
		}
	}
	return count
}

func (s *recordingStore) lastCall(operation string) *storeCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.calls) - 1; i >= 0; i-- {
		if s.calls[i].operation == operation {
			return s.calls[i]
		}
	}
	return nil
}

type sharedRecordingStore struct {
	*recordingStore
	saveReadFn func(*Key) error
}

func (s *sharedRecordingStore) SaveRead(key *Key) error {
	s.record("save_read", key, 0)
	if s.saveReadFn != nil {
		return s.saveReadFn(key)
	}
	return nil
}

type blockingRecordingStore struct {
	*recordingStore
	waitAndSaveFn func(context.Context, *Key) error
}

func (s *blockingRecordingStore) WaitAndSave(ctx context.Context, key *Key) error {
	s.record("wait_and_save", key, 0)
	if s.waitAndSaveFn != nil {
		return s.waitAndSaveFn(ctx, key)
	}
	return nil
}

type blockingSharedRecordingStore struct {
	*recordingStore
	saveReadFn        func(*Key) error
	waitAndSaveFn     func(context.Context, *Key) error
	waitAndSaveReadFn func(context.Context, *Key) error
}

func (s *blockingSharedRecordingStore) SaveRead(key *Key) error {
	s.record("save_read", key, 0)
	if s.saveReadFn != nil {
		return s.saveReadFn(key)
	}
	return nil
}

func (s *blockingSharedRecordingStore) WaitAndSave(ctx context.Context, key *Key) error {
	s.record("wait_and_save", key, 0)
	if s.waitAndSaveFn != nil {
		return s.waitAndSaveFn(ctx, key)
	}
	return nil
}

func (s *blockingSharedRecordingStore) WaitAndSaveRead(ctx context.Context, key *Key) error {
	s.record("wait_and_save_read", key, 0)
	if s.waitAndSaveReadFn != nil {
		return s.waitAndSaveReadFn(ctx, key)
	}
	return nil
}

type strategyStub struct {
	isMetFn    func(successes, total int) bool
	canBeMetFn func(failures, total int) bool
}

func (s strategyStub) IsMet(successes, total int) bool {
	return s.isMetFn(successes, total)
}

func (s strategyStub) CanBeMet(failures, total int) bool {
	return s.canBeMetFn(failures, total)
}

// memoryLeaseBackend is a standard-library-only test backend used to exercise
// the observable contracts of stores whose external versions depend on clients
// or remote services. Each Go adapter still has its own constructor and
// store-specific tests; only the external service is replaced by this fake.
type memoryLeaseBackend struct {
	mu      sync.Mutex
	leases  map[string]map[string]BackendLockMode
	expires map[string]time.Time
	fail    error

	requireTable             bool
	missingTableFailures     int
	tableExists              bool
	transactionActive        bool
	supportsTransactionalDDL bool
	schemaCalls              []string
	ttlIndexCreated          bool
}

func newMemoryLeaseBackend() *memoryLeaseBackend {
	return &memoryLeaseBackend{
		leases:  make(map[string]map[string]BackendLockMode),
		expires: make(map[string]time.Time),
	}
}

func (b *memoryLeaseBackend) Acquire(_ context.Context, resource, token string, mode BackendLockMode, ttl time.Duration, _ bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return b.fail
	}
	if b.missingTableFailures > 0 {
		b.missingTableFailures--
		b.schemaCalls = append(b.schemaCalls, "insert_missing_table")
		return ErrTableNotFound
	}
	if b.requireTable && !b.tableExists {
		b.schemaCalls = append(b.schemaCalls, "insert_missing_table")
		return ErrTableNotFound
	}
	if b.requireTable {
		b.schemaCalls = append(b.schemaCalls, "insert")
	}
	b.expireLocked(resource)
	owners := b.leases[resource]
	if owners == nil {
		owners = make(map[string]BackendLockMode)
		b.leases[resource] = owners
	}
	if current, ok := owners[token]; ok {
		if current == mode {
			b.setExpiryLocked(resource, ttl)
			return nil
		}
		if mode == BackendWrite && len(owners) > 1 {
			return ErrLockConflicted
		}
		owners[token] = mode
		b.setExpiryLocked(resource, ttl)
		return nil
	}
	if mode == BackendWrite && len(owners) != 0 {
		return ErrLockConflicted
	}
	for _, current := range owners {
		if current == BackendWrite {
			return ErrLockConflicted
		}
	}
	owners[token] = mode
	b.setExpiryLocked(resource, ttl)
	return nil
}

func (b *memoryLeaseBackend) Delete(_ context.Context, resource, token string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return b.fail
	}
	delete(b.leases[resource], token)
	if len(b.leases[resource]) == 0 {
		delete(b.leases, resource)
		delete(b.expires, resource)
	}
	return nil
}

func (b *memoryLeaseBackend) Exists(_ context.Context, resource, token string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return false, b.fail
	}
	b.expireLocked(resource)
	_, ok := b.leases[resource][token]
	return ok, nil
}

func (b *memoryLeaseBackend) Refresh(_ context.Context, resource, token string, ttl time.Duration) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return b.fail
	}
	b.expireLocked(resource)
	if _, ok := b.leases[resource][token]; !ok {
		return ErrLockConflicted
	}
	b.setExpiryLocked(resource, ttl)
	return nil
}

func (b *memoryLeaseBackend) ForceRelease(resource string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.leases, resource)
	delete(b.expires, resource)
}

func (b *memoryLeaseBackend) CreateLockTable(_ context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.schemaCalls = append(b.schemaCalls, "create_table")
	b.tableExists = true
	return nil
}

func (b *memoryLeaseBackend) TransactionActive() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.transactionActive
}

func (b *memoryLeaseBackend) SupportsTransactionalDDL() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.supportsTransactionalDDL
}

func (b *memoryLeaseBackend) CreateTTLIndex(_ context.Context, database, collection string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.schemaCalls = append(b.schemaCalls, "create_ttl_index:"+database+"/"+collection)
	b.ttlIndexCreated = true
	return nil
}

func (b *memoryLeaseBackend) setFailure(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.fail = err
}

func (b *memoryLeaseBackend) setExpiryLocked(resource string, ttl time.Duration) {
	if ttl > 0 {
		b.expires[resource] = time.Now().Add(ttl)
	}
}

func (b *memoryLeaseBackend) expireLocked(resource string) {
	if expires, ok := b.expires[resource]; ok && !time.Now().Before(expires) {
		delete(b.leases, resource)
		delete(b.expires, resource)
	}
}
