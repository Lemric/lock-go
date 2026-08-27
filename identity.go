package lock

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// ownerID is a process-unique, allocation-free identity for one logical Key.
// It is deliberately comparable so local stores can use it directly as a map
// key without converting it to a string.
type ownerID struct {
	Prefix   uint64
	Sequence uint64
}

var ownerSource struct {
	once     sync.Once
	prefix   uint64
	secret   [32]byte
	sequence atomic.Uint64
}

func initializeOwnerSource() {
	if _, err := rand.Read(ownerSource.secret[:]); err != nil {
		// NewKey cannot return an error. Entropy failure is therefore handled by
		// a process-local fallback that still guarantees uniqueness through the
		// atomic sequence. Remote token opacity remains best-effort in this
		// exceptionally rare environment failure.
		binary.LittleEndian.PutUint64(ownerSource.secret[:8], uint64(time.Now().UnixNano()))
		binary.LittleEndian.PutUint64(ownerSource.secret[8:16], uint64(os.Getpid()))
		fallback := sha256.Sum256(ownerSource.secret[:16])
		ownerSource.secret = fallback
	}
	ownerSource.prefix = binary.LittleEndian.Uint64(ownerSource.secret[:8])
	if ownerSource.prefix == 0 {
		ownerSource.prefix = 1
	}
}

func newOwnerID() ownerID {
	ownerSource.once.Do(initializeOwnerSource)
	return ownerID{Prefix: ownerSource.prefix, Sequence: ownerSource.sequence.Add(1)}
}

func (id ownerID) isZero() bool {
	return id.Prefix == 0 && id.Sequence == 0
}

func ownerToken(id ownerID, namespaceDigest [32]byte) string {
	ownerSource.once.Do(initializeOwnerSource)
	var input [80]byte
	copy(input[:32], ownerSource.secret[:])
	binary.LittleEndian.PutUint64(input[32:40], id.Prefix)
	binary.LittleEndian.PutUint64(input[40:48], id.Sequence)
	copy(input[48:], namespaceDigest[:])
	digest := sha256.Sum256(input[:])
	var encoded [32]byte
	base64.RawURLEncoding.Encode(encoded[:], digest[:24])
	return string(encoded[:])
}
