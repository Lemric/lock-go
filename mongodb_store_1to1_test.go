package lock

import (
	"context"
	"testing"
	"time"
)

func TestMongoDbStoreTestOneToOne(t *testing.T) {
	t.Run("testCreateIndex", func(t *testing.T) {
		backend := newMemoryLeaseBackend()
		store, err := NewMongoDBStore(backend, MongoDBOptions{Database: "test", Collection: "lock", DefaultTTL: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.CreateTTLIndex(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !backend.ttlIndexCreated {
			t.Fatal("expires_at TTL index was not created")
		}
	})
	t.Run("testConstructionMethods", func(t *testing.T) {
		cases := []struct {
			name, uri string
			options   MongoDBOptions
		}{
			{"manager_and_options", "", MongoDBOptions{Database: "test", Collection: "lock"}},
			{"dsn_with_collection", "mongodb://localhost/test?collection=lock", MongoDBOptions{}},
			{"dsn_and_collection_option", "mongodb://localhost/test", MongoDBOptions{Collection: "lock"}},
			{"root_dsn_and_options", "mongodb://localhost/", MongoDBOptions{Database: "test", Collection: "lock"}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) { contractMongoConstruction(t, tc.uri, tc.options) })
		}
	})
	t.Run("testConstructWithClient", func(t *testing.T) {
		contractMongoConstruction(t, "", MongoDBOptions{Database: "test", Collection: "lock", Source: MongoSourceClient})
	})
	t.Run("testConstructWithDatabase", func(t *testing.T) {
		contractMongoConstruction(t, "", MongoDBOptions{Database: "test", Collection: "lock", Source: MongoSourceDatabase})
	})
	t.Run("testConstructWithCollection", func(t *testing.T) {
		contractMongoConstruction(t, "", MongoDBOptions{Database: "test", Collection: "lock", Source: MongoSourceCollection})
	})
	t.Run("testUriPrecedence", func(t *testing.T) {
		got, err := ParseMongoDBStoreDSN("mongodb://localhost/test_uri?collection=lock_uri", MongoDBOptions{Database: "test_option", Collection: "lock_option"})
		if err != nil {
			t.Fatal(err)
		}
		if got.Database != "test_uri" || got.Collection != "lock_uri" {
			t.Fatalf("options=%+v", got)
		}
	})
	t.Run("testInvalidConstructionMethods", func(t *testing.T) {
		cases := []struct {
			name, uri string
			options   MongoDBOptions
		}{
			{"manager_missing_database", "", MongoDBOptions{Collection: "lock"}},
			{"manager_missing_collection", "", MongoDBOptions{Database: "test"}},
			{"dsn_missing_database", "mongodb://localhost/?collection=lock", MongoDBOptions{}},
			{"dsn_missing_collection", "mongodb://localhost/test", MongoDBOptions{}},
			{"dsn_missing_both", "mongodb://localhost/", MongoDBOptions{}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ParseMongoDBStoreDSN(tc.uri, tc.options); err == nil {
					t.Fatal("expected invalid constructor arguments")
				}
			})
		}
	})
	t.Run("testUriCollectionStrip", func(t *testing.T) {
		cases := []struct {
			name, uri string
			options   MongoDBOptions
			want      string
		}{
			{"root_collection_query", "mongodb://localhost/?collection=lock", MongoDBOptions{Database: "test"}, "mongodb://localhost/"},
			{"root_collection_option", "mongodb://localhost/", MongoDBOptions{Database: "test", Collection: "lock"}, "mongodb://localhost/"},
			{"database_collection_query", "mongodb://localhost/test?collection=lock", MongoDBOptions{}, "mongodb://localhost/test"},
			{"database_collection_option", "mongodb://localhost/test", MongoDBOptions{Collection: "lock"}, "mongodb://localhost/test"},
			{"root_collection_before_replica", "mongodb://localhost/?collection=lock&replicaSet=repl", MongoDBOptions{Database: "test"}, "mongodb://localhost/?replicaSet=repl"},
			{"root_replica_collection_option", "mongodb://localhost/?replicaSet=repl", MongoDBOptions{Database: "test", Collection: "lock"}, "mongodb://localhost/?replicaSet=repl"},
			{"database_collection_before_replica", "mongodb://localhost/test?collection=lock&replicaSet=repl", MongoDBOptions{}, "mongodb://localhost/test?replicaSet=repl"},
			{"database_replica_collection_option", "mongodb://localhost/test?replicaSet=repl", MongoDBOptions{Collection: "lock"}, "mongodb://localhost/test?replicaSet=repl"},
			{"duplicate_read_preference_tags", "mongodb://localhost/test?readPreferenceTags=dc:foo&collection=lock&readPreferenceTags=dc:bar", MongoDBOptions{}, "mongodb://localhost/test?readPreferenceTags=dc:foo&readPreferenceTags=dc:bar"},
			{"collection_between_similar_keys", "mongodb://localhost?foo_collection=x&collection=lock&bar_collection=x#collection=x", MongoDBOptions{Database: "test"}, "mongodb://localhost?foo_collection=x&bar_collection=x#collection=x"},
			{"collection_first", "mongodb://localhost?collection=lock&foo_collection=x&bar_collection=x#collection=x", MongoDBOptions{Database: "test"}, "mongodb://localhost?foo_collection=x&bar_collection=x#collection=x"},
			{"collection_last", "mongodb://localhost?foo_collection=x&bar_collection=x&collection=lock#collection=x", MongoDBOptions{Database: "test"}, "mongodb://localhost?foo_collection=x&bar_collection=x#collection=x"},
			{"collection_in_password", "mongodb://user:?collection=a@localhost?collection=lock", MongoDBOptions{Database: "test"}, "mongodb://user:?collection=a@localhost"},
			{"ampersand_in_password", "mongodb://user:&collection=a@localhost/?collection=lock", MongoDBOptions{Database: "test"}, "mongodb://user:&collection=a@localhost/"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got, err := ParseMongoDBStoreDSN(tc.uri, tc.options)
				if err != nil {
					t.Fatal(err)
				}
				if got.URI != tc.want {
					t.Fatalf("URI=%q want=%q", got.URI, tc.want)
				}
			})
		}
	})
}

func contractMongoConstruction(t *testing.T, uri string, options MongoDBOptions) {
	t.Helper()
	var err error
	if uri != "" {
		options, err = ParseMongoDBStoreDSN(uri, options)
		if err != nil {
			t.Fatal(err)
		}
	}
	if options.DefaultTTL == 0 {
		options.DefaultTTL = 5 * time.Second
	}
	store, err := NewMongoDBStore(newMemoryLeaseBackend(), options)
	if err != nil {
		t.Fatal(err)
	}
	contractSaveExistsDelete(t, store)
}

func TestMongoDbStoreFactoryTestOneToOne(t *testing.T) {
	t.Run("testCreateMongoDbCollectionStore", func(t *testing.T) {
		store, err := NewMongoDBStore(newMemoryLeaseBackend(), MongoDBOptions{Database: "test", Collection: "lock", Source: MongoSourceCollection, DefaultTTL: 5 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		if store == nil {
			t.Fatal("nil MongoDB store")
		}
	})
	t.Run("testCreateMongoDbCollectionStoreAsDsn", func(t *testing.T) {
		options, err := ParseMongoDBStoreDSN("mongodb://localhost/test?collection=lock", MongoDBOptions{})
		if err != nil {
			t.Fatal(err)
		}
		store, err := NewMongoDBStore(newMemoryLeaseBackend(), options)
		if err != nil {
			t.Fatal(err)
		}
		if store == nil {
			t.Fatal("nil MongoDB store")
		}
	})
}
