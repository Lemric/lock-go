package lock

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/maphash"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type memoryLock struct {
	writer  ownerID
	reader  ownerID
	readers map[ownerID]struct{}
}

type memoryShard struct {
	mu    sync.Mutex
	locks map[string]memoryLock
}

const inMemoryShardCount = 64

// InMemoryStore keeps process-local locks. A store instance owns its own lock
// namespace, so independently constructed stores do not share locks.
type InMemoryStore struct {
	seedOnce sync.Once
	seed     maphash.Seed
	shards   [inMemoryShardCount]memoryShard
}

func NewInMemoryStore() *InMemoryStore {
	store := &InMemoryStore{}
	store.seedOnce.Do(func() { store.seed = maphash.MakeSeed() })
	return store
}

func (s *InMemoryStore) Save(key *Key) error     { return s.acquire(key, BackendWrite) }
func (s *InMemoryStore) SaveRead(key *Key) error { return s.acquire(key, BackendRead) }

func (s *InMemoryStore) acquire(key *Key, mode BackendLockMode) error {
	if key == nil {
		return fmt.Errorf("lock: nil key")
	}
	resource, owner, expired := key.identitySnapshot()
	if expired {
		_ = s.Delete(key)
		return ErrLockExpired
	}
	shard := s.shard(resource)
	shard.mu.Lock()
	if shard.locks == nil {
		shard.locks = make(map[string]memoryLock)
	}
	lock := shard.locks[resource]
	var err error
	if mode == BackendWrite {
		err = lock.acquireWrite(owner)
	} else {
		err = lock.acquireRead(owner)
	}
	if err == nil {
		shard.locks[resource] = lock
	}
	shard.mu.Unlock()
	return err
}

func (lock *memoryLock) acquireWrite(owner ownerID) error {
	if lock.writer == owner {
		return nil
	}
	if !lock.writer.isZero() {
		return ErrLockConflicted
	}
	if lock.readers != nil {
		if len(lock.readers) != 1 {
			return ErrLockConflicted
		}
		if _, owned := lock.readers[owner]; !owned {
			return ErrLockConflicted
		}
		lock.readers = nil
		lock.writer = owner
		return nil
	}
	if lock.reader.isZero() {
		lock.writer = owner
		return nil
	}
	if lock.reader != owner {
		return ErrLockConflicted
	}
	lock.reader = ownerID{}
	lock.writer = owner
	return nil
}

func (lock *memoryLock) acquireRead(owner ownerID) error {
	if !lock.writer.isZero() {
		if lock.writer != owner {
			return ErrLockConflicted
		}
		lock.writer = ownerID{}
		lock.reader = owner
		return nil
	}
	if lock.readers != nil {
		lock.readers[owner] = struct{}{}
		return nil
	}
	if lock.reader.isZero() {
		lock.reader = owner
		return nil
	}
	if lock.reader == owner {
		return nil
	}
	lock.readers = make(map[ownerID]struct{}, 2)
	lock.readers[lock.reader] = struct{}{}
	lock.readers[owner] = struct{}{}
	lock.reader = ownerID{}
	return nil
}

func (s *InMemoryStore) Delete(key *Key) error {
	if key == nil {
		return nil
	}
	resource, owner, _ := key.identitySnapshot()
	shard := s.shard(resource)
	shard.mu.Lock()
	lock, ok := shard.locks[resource]
	if !ok {
		shard.mu.Unlock()
		return nil
	}
	if lock.writer == owner {
		lock.writer = ownerID{}
	}
	if lock.reader == owner {
		lock.reader = ownerID{}
	}
	if lock.readers != nil {
		delete(lock.readers, owner)
	}
	if lock.empty() {
		delete(shard.locks, resource)
	} else {
		shard.locks[resource] = lock
	}
	shard.mu.Unlock()
	return nil
}

func (s *InMemoryStore) Exists(key *Key) (bool, error) {
	if key == nil {
		return false, nil
	}
	resource, owner, expired := key.identitySnapshot()
	if expired {
		return false, nil
	}
	shard := s.shard(resource)
	shard.mu.Lock()
	lock, ok := shard.locks[resource]
	owned := ok && lock.ownedBy(owner)
	shard.mu.Unlock()
	return owned, nil
}

func (s *InMemoryStore) shard(resource string) *memoryShard {
	s.seedOnce.Do(func() { s.seed = maphash.MakeSeed() })
	index := maphash.String(s.seed, resource) & (inMemoryShardCount - 1)
	return &s.shards[index]
}

func (lock memoryLock) empty() bool {
	return lock.writer.isZero() && lock.reader.isZero() && len(lock.readers) == 0
}

func (lock memoryLock) ownedBy(owner ownerID) bool {
	if lock.writer == owner || lock.reader == owner {
		return true
	}
	_, ok := lock.readers[owner]
	return ok
}

func (*InMemoryStore) PutOffExpiration(*Key, time.Duration) error { return nil }

type NullStore struct{}

func NewNullStore() *NullStore                                { return &NullStore{} }
func (*NullStore) Save(*Key) error                            { return nil }
func (*NullStore) SaveRead(*Key) error                        { return nil }
func (*NullStore) Delete(*Key) error                          { return nil }
func (*NullStore) Exists(*Key) (bool, error)                  { return false, nil }
func (*NullStore) PutOffExpiration(*Key, time.Duration) error { return nil }

type fileLockState struct {
	file *os.File
	mode BackendLockMode
}

type FileStore struct {
	directory string
	stateKey  string
}

func NewFileStore(directory string) (*FileStore, error) {
	if directory == "" {
		directory = os.TempDir()
	}
	if err := os.MkdirAll(directory, 0o777); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}
	info, err := os.Stat(directory)
	if err != nil {
		return nil, fmt.Errorf("inspect lock directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("lock path is not a directory")
	}
	if info.Mode().Perm()&0o222 == 0 && os.Geteuid() != 0 {
		return nil, fmt.Errorf("lock directory is not writable")
	}
	absolute, err := filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	return &FileStore{directory: absolute, stateKey: "lock.flock." + absolute}, nil
}

func (s *FileStore) Save(key *Key) error     { return s.acquire(key, BackendWrite) }
func (s *FileStore) SaveRead(key *Key) error { return s.acquire(key, BackendRead) }

func (s *FileStore) acquire(key *Key, mode BackendLockMode) error {
	if key == nil {
		return fmt.Errorf("lock: nil key")
	}
	if value, ok := key.State(s.stateKey); ok {
		if state, valid := value.(*fileLockState); valid {
			operation := syscall.LOCK_EX | syscall.LOCK_NB
			if mode == BackendRead {
				operation = syscall.LOCK_SH | syscall.LOCK_NB
			}
			if err := syscall.Flock(int(state.file.Fd()), operation); err != nil {
				if errors.Is(err, syscall.EWOULDBLOCK) {
					return ErrLockConflicted
				}
				return err
			}
			state.mode = mode
			return nil
		}
	}
	file, err := os.OpenFile(s.fileName(key.String()), os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return fmt.Errorf("open lock file: %w", err)
	}
	operation := syscall.LOCK_EX | syscall.LOCK_NB
	if mode == BackendRead {
		operation = syscall.LOCK_SH | syscall.LOCK_NB
	}
	if err := syscall.Flock(int(file.Fd()), operation); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return ErrLockConflicted
		}
		return fmt.Errorf("flock: %w", err)
	}
	key.SetState(s.stateKey, &fileLockState{file: file, mode: mode})
	key.MarkUnserializable()
	return nil
}

func (s *FileStore) WaitAndSave(ctx context.Context, key *Key) error {
	return s.wait(ctx, key, BackendWrite)
}

func (s *FileStore) WaitAndSaveRead(ctx context.Context, key *Key) error {
	return s.wait(ctx, key, BackendRead)
}

func (s *FileStore) wait(ctx context.Context, key *Key, mode BackendLockMode) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	err := s.acquire(key, mode)
	if err == nil || !errors.Is(err, ErrLockConflicted) {
		return err
	}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			err = s.acquire(key, mode)
			if err == nil || !errors.Is(err, ErrLockConflicted) {
				return err
			}
		}
	}
}

func (s *FileStore) Delete(key *Key) error {
	if key == nil {
		return nil
	}
	value, ok := key.State(s.stateKey)
	if !ok {
		return nil
	}
	state, ok := value.(*fileLockState)
	if !ok {
		return nil
	}
	unlockErr := syscall.Flock(int(state.file.Fd()), syscall.LOCK_UN)
	closeErr := state.file.Close()
	key.RemoveState(s.stateKey)
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}

func (s *FileStore) Exists(key *Key) (bool, error) {
	if key == nil {
		return false, nil
	}
	value, ok := key.State(s.stateKey)
	if !ok {
		return false, nil
	}
	state, ok := value.(*fileLockState)
	return ok && state.file != nil, nil
}

func (*FileStore) PutOffExpiration(*Key, time.Duration) error { return nil }

func (s *FileStore) fileName(resource string) string {
	var sanitized [50]byte
	sanitizedLength := 0
	inUnsafeRun := false
	for index := 0; index < len(resource) && sanitizedLength < len(sanitized); index++ {
		character := resource[index]
		if isSafeFileNameCharacter(character) {
			sanitized[sanitizedLength] = character
			sanitizedLength++
			inUnsafeRun = false
			continue
		}
		if !inUnsafeRun {
			sanitized[sanitizedLength] = '-'
			sanitizedLength++
			inUnsafeRun = true
		}
	}

	sum := sha256.Sum256([]byte(resource))
	var encodedHash [44]byte // base64.StdEncoding.EncodedLen(sha256.Size)
	base64.StdEncoding.Encode(encodedHash[:], sum[:])
	for index := 0; index < 7; index++ {
		if encodedHash[index] == '/' {
			encodedHash[index] = '_'
		}
	}

	needsSeparator := len(s.directory) > 0 && s.directory[len(s.directory)-1] != byte(filepath.Separator)
	pathLength := len(s.directory) + len("sf..lock") + sanitizedLength + 1 + 7
	if needsSeparator {
		pathLength++
	}
	var path strings.Builder
	path.Grow(pathLength)
	path.WriteString(s.directory)
	if needsSeparator {
		path.WriteByte(byte(filepath.Separator))
	}
	path.WriteString("sf.")
	path.Write(sanitized[:sanitizedLength])
	path.WriteByte('.')
	path.Write(encodedHash[:7])
	path.WriteString(".lock")
	return path.String()
}

func isSafeFileNameCharacter(character byte) bool {
	return character >= 'a' && character <= 'z' ||
		character >= 'A' && character <= 'Z' ||
		character >= '0' && character <= '9' ||
		character == '.' || character == '_' || character == '-'
}

func OpenStore(dsn string) (Store, error) {
	switch {
	case dsn == "in-memory":
		return NewInMemoryStore(), nil
	case dsn == "null":
		return NewNullStore(), nil
	case dsn == "flock":
		return NewFileStore(os.TempDir())
	case strings.HasPrefix(dsn, "flock://"):
		path := strings.TrimPrefix(dsn, "flock://")
		if path == "" {
			path = os.TempDir()
		}
		return NewFileStore(path)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedStore, dsn)
	}
}
