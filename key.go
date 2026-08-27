package lock

import (
	"crypto/sha256"
	"sync"
	"time"
)

const keyEncodingVersion = 1

type Key struct {
	mu sync.RWMutex

	resource        string
	owner           ownerID
	backendTokenKey string
	backendToken    string
	expiresAt       time.Time
	hasExpiry       bool
	state           map[string]any
	serializable    bool
}

type keyWire struct {
	Version   uint8
	Resource  string
	Owner     ownerID
	TokenKey  string
	Token     string
	ExpiresAt time.Time
	HasExpiry bool
	State     map[string]any
}

func NewKey(resource string) *Key {
	return &Key{resource: resource, owner: newOwnerID(), serializable: true}
}

func (k *Key) String() string {
	if k == nil {
		return ""
	}
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.resource
}

func (k *Key) State(name string) (any, bool) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if name == k.backendTokenKey && k.backendToken != "" {
		return k.backendToken, true
	}
	value, ok := k.state[name]
	return value, ok
}

func (k *Key) SetState(name string, value any) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if name == k.backendTokenKey {
		if token, ok := value.(string); ok && token != "" {
			k.backendToken = token
			delete(k.state, name)
			return
		}
		k.backendTokenKey = ""
		k.backendToken = ""
	}
	if k.state == nil {
		k.state = make(map[string]any)
	}
	k.state[name] = value
}

func (k *Key) identitySnapshot() (string, ownerID, bool) {
	k.mu.RLock()
	if !k.owner.isZero() {
		resource, owner := k.resource, k.owner
		expired := k.hasExpiry && !time.Now().Before(k.expiresAt)
		k.mu.RUnlock()
		return resource, owner, expired
	}
	k.mu.RUnlock()

	k.mu.Lock()
	defer k.mu.Unlock()
	if k.owner.isZero() {
		k.owner = newOwnerID()
	}
	return k.resource, k.owner, k.hasExpiry && !time.Now().Before(k.expiresAt)
}

func (k *Key) ownershipToken(namespace string, namespaceDigest [sha256.Size]byte) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.owner.isZero() {
		k.owner = newOwnerID()
	}
	if k.backendTokenKey == namespace && k.backendToken != "" {
		return k.backendToken
	}
	if value, ok := k.state[namespace].(string); ok && value != "" {
		return value
	}
	token := ownerToken(k.owner, namespaceDigest)
	if k.backendToken == "" {
		k.backendTokenKey = namespace
		k.backendToken = token
		return token
	}
	if k.state == nil {
		k.state = make(map[string]any)
	}
	k.state[namespace] = token
	return token
}

func (k *Key) adoptOwnershipToken(namespace, token string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.owner.isZero() {
		k.owner = newOwnerID()
	}
	if k.backendTokenKey == namespace && k.backendToken != "" {
		return k.backendToken
	}
	if k.backendToken == "" {
		k.backendTokenKey = namespace
		k.backendToken = token
		return token
	}
	if k.state == nil {
		k.state = make(map[string]any)
	}
	k.state[namespace] = token
	return token
}

func (k *Key) cachedOwnershipToken(namespace string) (string, bool) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if k.backendTokenKey == namespace && k.backendToken != "" {
		return k.backendToken, true
	}
	token, ok := k.state[namespace].(string)
	return token, ok && token != ""
}

func (k *Key) RemoveState(name string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if name == k.backendTokenKey {
		k.backendTokenKey = ""
		k.backendToken = ""
	}
	delete(k.state, name)
}

func (k *Key) MarkUnserializable() {
	k.mu.Lock()
	k.serializable = false
	k.mu.Unlock()
}

func (k *Key) ResetLifetime() {
	k.mu.Lock()
	k.expiresAt = time.Time{}
	k.hasExpiry = false
	k.mu.Unlock()
}

func (k *Key) ReduceLifetime(ttl time.Duration) {
	k.mu.Lock()
	defer k.mu.Unlock()
	// Binary encodings preserve wall time but not Go's process-local monotonic
	// clock reading. Keep deadlines in wall-clock form from the outset so an
	// encoded and decoded key have the same ordering and remaining lifetime.
	deadline := time.Now().Add(ttl).Round(0)
	if !k.hasExpiry || deadline.Before(k.expiresAt) {
		k.expiresAt = deadline
		k.hasExpiry = true
	}
}

func (k *Key) RemainingLifetime() (time.Duration, bool) {
	k.mu.RLock()
	defer k.mu.RUnlock()
	if !k.hasExpiry {
		return 0, false
	}
	return time.Until(k.expiresAt), true
}

func (k *Key) Expired() bool {
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.hasExpiry && !time.Now().Before(k.expiresAt)
}

func (k *Key) UnmarshalBinary(payload []byte) error {
	decoded, err := decodeKey(payload)
	if err != nil {
		return err
	}
	k.mu.Lock()
	k.resource = decoded.resource
	k.owner = decoded.owner
	k.backendTokenKey = decoded.backendTokenKey
	k.backendToken = decoded.backendToken
	k.expiresAt = decoded.expiresAt
	k.hasExpiry = decoded.hasExpiry
	k.state = decoded.state
	k.serializable = true
	k.mu.Unlock()
	return nil
}
