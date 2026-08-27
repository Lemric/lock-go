package lock

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

const remoteDefaultTTL = 300 * time.Second

var (
	_ SharedStore         = (*RedisStore)(nil)
	_ Store               = (*MemcachedStore)(nil)
	_ Store               = (*MongoDBStore)(nil)
	_ Store               = (*SQLStore)(nil)
	_ BlockingStore       = (*MySQLStore)(nil)
	_ BlockingSharedStore = (*PostgreSQLStore)(nil)
	_ BlockingStore       = (*SemaphoreStore)(nil)
	_ Store               = (*ZooKeeperStore)(nil)
	_ Store               = (*DynamoDBStore)(nil)
)

type RedisStore struct{ store *backendStore }

func NewRedisStore(backend LeaseBackend, defaultTTL time.Duration) (*RedisStore, error) {
	base, err := newBackendStore(backend, "lock.redis.token", "", defaultTTL, time.Nanosecond)
	if err != nil {
		return nil, err
	}
	return &RedisStore{store: base}, nil
}

func (s *RedisStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *RedisStore) SaveRead(key *Key) error       { return s.store.SaveRead(key) }
func (s *RedisStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *RedisStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *RedisStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}

type MemcachedStore struct{ store *backendStore }

func NewMemcachedStore(backend LeaseBackend, defaultTTL time.Duration) (*MemcachedStore, error) {
	base, err := newBackendStore(backend, "lock.memcached.token", "", defaultTTL, time.Second)
	if err != nil {
		return nil, err
	}
	return &MemcachedStore{store: base}, nil
}

func (s *MemcachedStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *MemcachedStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *MemcachedStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *MemcachedStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}

type MongoSource uint8

const (
	MongoSourceClient MongoSource = iota
	MongoSourceDatabase
	MongoSourceCollection
)

type MongoDBOptions struct {
	URI        string
	Database   string
	Collection string
	DefaultTTL time.Duration
	Source     MongoSource
}

type MongoDBStore struct {
	store      *backendStore
	database   string
	collection string
}

func NewMongoDBStore(backend LeaseBackend, options MongoDBOptions) (*MongoDBStore, error) {
	if options.Database == "" || options.Collection == "" {
		return nil, fmt.Errorf("lock: MongoDB database and collection are required")
	}
	if options.DefaultTTL == 0 {
		options.DefaultTTL = remoteDefaultTTL
	}
	base, err := newBackendStore(backend, "lock.mongodb.token", "", options.DefaultTTL, time.Nanosecond)
	if err != nil {
		return nil, err
	}
	return &MongoDBStore{store: base, database: options.Database, collection: options.Collection}, nil
}

func (s *MongoDBStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *MongoDBStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *MongoDBStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *MongoDBStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}

func ParseMongoDBStoreDSN(uri string, options MongoDBOptions) (MongoDBOptions, error) {
	if uri == "" {
		if options.Database == "" || options.Collection == "" {
			return options, fmt.Errorf("lock: MongoDB database and collection are required")
		}
		return options, nil
	}
	if !strings.HasPrefix(uri, "mongodb://") && !strings.HasPrefix(uri, "mongodb+srv://") {
		return options, fmt.Errorf("lock: invalid MongoDB URI")
	}
	queryStart := mongoQueryStart(uri)
	prefix, rawQuery, fragment := uri, "", ""
	if hash := strings.IndexByte(prefix, '#'); hash >= 0 {
		fragment = prefix[hash:]
		prefix = prefix[:hash]
	}
	if queryStart >= 0 && queryStart < len(prefix) {
		rawQuery = prefix[queryStart+1:]
		prefix = prefix[:queryStart]
	}
	kept := make([]string, 0)
	for _, part := range strings.Split(rawQuery, "&") {
		if part == "" {
			continue
		}
		name, value, found := strings.Cut(part, "=")
		decodedName, _ := url.QueryUnescape(name)
		if decodedName == "collection" {
			if decoded, err := url.QueryUnescape(value); err == nil {
				options.Collection = decoded
			}
			continue
		}
		if !found {
			kept = append(kept, name)
		} else {
			kept = append(kept, name+"="+value)
		}
	}
	if database := mongoDatabase(prefix); database != "" {
		options.Database = database
	}
	options.URI = prefix
	if len(kept) > 0 {
		options.URI += "?" + strings.Join(kept, "&")
	}
	options.URI += fragment
	if options.Database == "" || options.Collection == "" {
		return options, fmt.Errorf("lock: MongoDB database and collection are required")
	}
	return options, nil
}

func mongoQueryStart(uri string) int {
	start := strings.Index(uri, "://") + 3
	if start < 3 {
		return -1
	}
	at := strings.LastIndex(uri[start:], "@")
	if at >= 0 {
		start += at + 1
	}
	if index := strings.IndexByte(uri[start:], '?'); index >= 0 {
		return start + index
	}
	return -1
}

func mongoDatabase(uri string) string {
	withoutScheme := uri[strings.Index(uri, "://")+3:]
	if at := strings.LastIndexByte(withoutScheme, '@'); at >= 0 {
		withoutScheme = withoutScheme[at+1:]
	}
	slash := strings.IndexByte(withoutScheme, '/')
	if slash < 0 || slash == len(withoutScheme)-1 {
		return ""
	}
	value := withoutScheme[slash+1:]
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return value
	}
	return decoded
}

func (s *MongoDBStore) CreateTTLIndex(ctx context.Context) error {
	creator, ok := s.store.backend.(interface {
		CreateTTLIndex(context.Context, string, string) error
	})
	if !ok {
		return fmt.Errorf("lock: backend does not support MongoDB TTL indexes")
	}
	return creator.CreateTTLIndex(ctx, s.database, s.collection)
}

type SQLStoreOptions struct {
	Dialect       string
	DefaultTTL    time.Duration
	Transactional bool
}

type SQLStore struct {
	store   *backendStore
	dialect string
}

func NewSQLStore(backend LeaseBackend, options SQLStoreOptions) (*SQLStore, error) {
	if options.Dialect == "" {
		options.Dialect = "generic"
	}
	if options.DefaultTTL == 0 {
		options.DefaultTTL = remoteDefaultTTL
	}
	base, err := newBackendStore(backend, "lock.sql.token", "", options.DefaultTTL, time.Second)
	if err != nil {
		return nil, err
	}
	return &SQLStore{store: base, dialect: strings.ToLower(options.Dialect)}, nil
}

func (s *SQLStore) Save(key *Key) error {
	err := s.store.Save(key)
	if !errors.Is(err, ErrTableNotFound) {
		return err
	}
	creator, canCreate := s.store.backend.(interface{ CreateLockTable(context.Context) error })
	transaction, active := s.store.backend.(interface{ TransactionActive() bool })
	ddl, knowsDDL := s.store.backend.(interface{ SupportsTransactionalDDL() bool })
	insideUnsupportedTransaction := active && transaction.TransactionActive() && knowsDDL && !ddl.SupportsTransactionalDDL()
	if canCreate && !insideUnsupportedTransaction {
		if createErr := creator.CreateLockTable(context.Background()); createErr != nil {
			return createErr
		}
	}
	return s.store.Save(key)
}

func (s *SQLStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *SQLStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *SQLStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}

func ParseSQLStoreDSN(dsn string) (SQLStoreOptions, error) {
	lower := strings.ToLower(dsn)
	dialect := "generic"
	switch {
	case strings.HasPrefix(lower, "sqlite"):
		dialect = "sqlite"
	case strings.HasPrefix(lower, "pgsql"), strings.HasPrefix(lower, "postgres"):
		dialect = "postgresql"
	case strings.HasPrefix(lower, "mysql"):
		dialect = "mysql"
	case strings.HasPrefix(lower, "oci"):
		dialect = "oracle"
	case strings.HasPrefix(lower, "sqlsrv"), strings.HasPrefix(lower, "mssql"):
		dialect = "sqlserver"
	default:
		return SQLStoreOptions{}, fmt.Errorf("%w: %s", ErrUnsupportedStore, dsn)
	}
	return SQLStoreOptions{Dialect: dialect, DefaultTTL: remoteDefaultTTL}, nil
}

type SQLSchema struct {
	mu     sync.RWMutex
	tables map[string][]string
}

func NewSQLSchema() *SQLSchema { return &SQLSchema{tables: make(map[string][]string)} }

func (s *SQLSchema) AddTable(name string, columns []string) {
	s.mu.Lock()
	s.tables[name] = append([]string(nil), columns...)
	s.mu.Unlock()
}

func (s *SQLSchema) HasTable(name string) bool {
	s.mu.RLock()
	_, ok := s.tables[name]
	s.mu.RUnlock()
	return ok
}

func (s *SQLSchema) Columns(name string) []string {
	s.mu.RLock()
	columns := append([]string(nil), s.tables[name]...)
	s.mu.RUnlock()
	return columns
}

func (*SQLStore) ConfigureSchema(schema *SQLSchema, sameDatabase func() bool) {
	if schema == nil || sameDatabase == nil || !sameDatabase() || schema.HasTable("lock_keys") {
		return
	}
	schema.AddTable("lock_keys", []string{"key_id", "key_token", "key_expiration"})
}

type SQLErrorMode uint8

const (
	SQLErrorModeException SQLErrorMode = iota
	SQLErrorModeSilent
)

type MySQLStoreOptions struct {
	Driver                   string
	ErrorMode                SQLErrorMode
	ServerVersion            string
	StringifyResults         bool
	NativePreparedStatements bool
}

type MySQLStore struct{ store *backendStore }

func NewMySQLStore(backend LeaseBackend, options MySQLStoreOptions) (*MySQLStore, error) {
	if options.Driver == "" {
		options.Driver = "mysql"
	}
	driver := strings.ToLower(options.Driver)
	if driver != "mysql" && driver != "mysql2" && driver != "pdo_mysql" && driver != "mysqli" {
		return nil, fmt.Errorf("lock: MySQL advisory locks require a MySQL driver")
	}
	if options.ErrorMode == SQLErrorModeSilent {
		return nil, fmt.Errorf("lock: MySQL advisory locks require exception error mode")
	}
	base, err := newBackendStore(backend, "lock.mysql.token", "", remoteDefaultTTL, time.Nanosecond)
	if err != nil {
		return nil, err
	}
	base.conflictMessage = "lock acquired by other connection"
	return &MySQLStore{store: base}, nil
}

func (s *MySQLStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *MySQLStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *MySQLStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *MySQLStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}
func (s *MySQLStore) WaitAndSave(ctx context.Context, key *Key) error {
	return s.store.WaitAndSave(ctx, key)
}

func ParseMySQLStoreDSN(dsn string) (MySQLStoreOptions, error) {
	lower := strings.ToLower(dsn)
	if !strings.HasPrefix(lower, "mysql:") && !strings.HasPrefix(lower, "mysql+") && !strings.HasPrefix(lower, "mysql2+") {
		return MySQLStoreOptions{}, fmt.Errorf("lock: invalid MySQL DSN")
	}
	return MySQLStoreOptions{Driver: "mysql", ErrorMode: SQLErrorModeException}, nil
}

type PostgreSQLStoreOptions struct{ Driver string }

type PostgreSQLStore struct{ store *backendStore }

func NewPostgreSQLStore(backend LeaseBackend, options PostgreSQLStoreOptions) (*PostgreSQLStore, error) {
	if options.Driver == "" {
		options.Driver = "pgsql"
	}
	driver := strings.ToLower(options.Driver)
	if driver != "pgsql" && driver != "postgres" && driver != "postgresql" && driver != "pdo_pgsql" {
		return nil, fmt.Errorf("lock: PostgreSQL advisory locks require a PostgreSQL driver")
	}
	base, err := newBackendStore(backend, "lock.postgresql.token", "", remoteDefaultTTL, time.Nanosecond)
	if err != nil {
		return nil, err
	}
	return &PostgreSQLStore{store: base}, nil
}

func (s *PostgreSQLStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *PostgreSQLStore) SaveRead(key *Key) error       { return s.store.SaveRead(key) }
func (s *PostgreSQLStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *PostgreSQLStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *PostgreSQLStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}
func (s *PostgreSQLStore) WaitAndSave(ctx context.Context, key *Key) error {
	return s.store.WaitAndSave(ctx, key)
}
func (s *PostgreSQLStore) WaitAndSaveRead(ctx context.Context, key *Key) error {
	return s.store.WaitAndSaveRead(ctx, key)
}

type SemaphoreStore struct {
	store     *backendStore
	projectID string
}

func NewSemaphoreStore(projectID string, backend LeaseBackend) (*SemaphoreStore, error) {
	base, err := newBackendStore(backend, "lock.semaphore.token", projectID+"\x00", 0, 0)
	if err != nil {
		return nil, err
	}
	base.markUnserializable = true
	return &SemaphoreStore{store: base, projectID: projectID}, nil
}

func (s *SemaphoreStore) ProjectID() string             { return s.projectID }
func (s *SemaphoreStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *SemaphoreStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *SemaphoreStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *SemaphoreStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}
func (s *SemaphoreStore) WaitAndSave(ctx context.Context, key *Key) error {
	return s.store.WaitAndSave(ctx, key)
}

type ZooKeeperOptions struct {
	Servers []string
	Path    string
}

type ZooKeeperStore struct{ store *backendStore }

func NewZooKeeperStore(backend LeaseBackend, root string) (*ZooKeeperStore, error) {
	base, err := newBackendStore(backend, "lock.zookeeper.token", strings.TrimSuffix(root, "/")+"\x00", 0, 0)
	if err != nil {
		return nil, err
	}
	base.markUnserializable = true
	return &ZooKeeperStore{store: base}, nil
}

func (s *ZooKeeperStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *ZooKeeperStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *ZooKeeperStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *ZooKeeperStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}

func ParseZooKeeperDSN(dsn string) (ZooKeeperOptions, error) {
	if !strings.HasPrefix(dsn, "zookeeper://") {
		return ZooKeeperOptions{}, fmt.Errorf("lock: invalid ZooKeeper DSN")
	}
	rest := strings.TrimPrefix(dsn, "zookeeper://")
	serverPart := rest
	path := "/"
	if index := strings.IndexAny(rest, "/?"); index >= 0 {
		serverPart = rest[:index]
		if rest[index] == '/' {
			path = strings.SplitN(rest[index:], "?", 2)[0]
		}
	}
	if serverPart == "" {
		return ZooKeeperOptions{}, fmt.Errorf("lock: ZooKeeper server is required")
	}
	return ZooKeeperOptions{Servers: strings.Split(serverPart, ","), Path: path}, nil
}

type DynamoDBStore struct{ store *backendStore }

func NewDynamoDBStore(backend LeaseBackend, defaultTTL time.Duration) (*DynamoDBStore, error) {
	if defaultTTL == 0 {
		defaultTTL = remoteDefaultTTL
	}
	base, err := newBackendStore(backend, "lock.dynamodb.token", "", defaultTTL, time.Nanosecond)
	if err != nil {
		return nil, err
	}
	return &DynamoDBStore{store: base}, nil
}

func (s *DynamoDBStore) Save(key *Key) error           { return s.store.Save(key) }
func (s *DynamoDBStore) Delete(key *Key) error         { return s.store.Delete(key) }
func (s *DynamoDBStore) Exists(key *Key) (bool, error) { return s.store.Exists(key) }
func (s *DynamoDBStore) PutOffExpiration(key *Key, ttl time.Duration) error {
	return s.store.PutOffExpiration(key, ttl)
}
