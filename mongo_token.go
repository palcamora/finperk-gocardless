package gocardless

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/nats-io/nats.go"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	// DefaultTokenMongoCollection is the MongoDB collection name used to store shared GoCardless tokens.
	DefaultTokenMongoCollection = "gocardless_tokens"
	// DefaultTokenMongoDocID is the singleton document _id used in the MongoDB token collection.
	DefaultTokenMongoDocID = "gocardless.tokens"
)

// TokenBackend identifies which shared persistence backend to use for GoCardless OAuth2 tokens.
type TokenBackend string

const (
	// TokenBackendNATS stores GoCardless tokens in NATS JetStream KV ("finperk-tokens").
	TokenBackendNATS TokenBackend = "nats"
	// TokenBackendMongo stores GoCardless tokens in MongoDB ("gocardless_tokens").
	TokenBackendMongo TokenBackend = "mongo"
	// TokenBackendMemory stores GoCardless tokens in local process memory.
	TokenBackendMemory TokenBackend = "memory"
)

// ParseTokenBackend normalizes a backend string ("nats" / "queue", "mongo" / "mongodb", "memory").
// Defaults to TokenBackendNATS when empty or unrecognized.
func ParseTokenBackend(raw string) TokenBackend {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "mongo", "mongodb":
		return TokenBackendMongo
	case "nats", "queue", "jetstream":
		return TokenBackendNATS
	case "memory", "mem":
		return TokenBackendMemory
	default:
		return TokenBackendNATS
	}
}

type mongoTokenDocument struct {
	ID               string    `bson:"_id"`
	AccessToken      string    `bson:"access_token"`
	AccessExpiresAt  time.Time `bson:"access_expires_at"`
	RefreshToken     string    `bson:"refresh_token"`
	RefreshExpiresAt time.Time `bson:"refresh_expires_at"`
	UpdatedAt        time.Time `bson:"updated_at"`
}

// MongoTokenStore implements TokenStore backed by a MongoDB collection.
type MongoTokenStore struct {
	coll  *mongo.Collection
	docID string
}

// NewMongoTokenStore creates a TokenStore backed by the given MongoDB database (collection "gocardless_tokens").
func NewMongoTokenStore(db *mongo.Database) (*MongoTokenStore, error) {
	if db == nil {
		return nil, errors.New("gocardless: mongodb database is nil")
	}
	return &MongoTokenStore{
		coll:  db.Collection(DefaultTokenMongoCollection),
		docID: DefaultTokenMongoDocID,
	}, nil
}

// NewMongoCollectionTokenStore creates a TokenStore backed by a custom MongoDB collection and document ID.
func NewMongoCollectionTokenStore(coll *mongo.Collection, docID string) (*MongoTokenStore, error) {
	if coll == nil {
		return nil, errors.New("gocardless: mongodb collection is nil")
	}
	if docID == "" {
		docID = DefaultTokenMongoDocID
	}
	return &MongoTokenStore{
		coll:  coll,
		docID: docID,
	}, nil
}

// GetTokens reads the shared GoCardless TokenPair from MongoDB.
func (s *MongoTokenStore) GetTokens(ctx context.Context) (*TokenPair, error) {
	if s == nil || s.coll == nil {
		return nil, nil
	}
	var doc mongoTokenDocument
	err := s.coll.FindOne(ctx, bson.M{"_id": s.docID}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, err
	}
	return &TokenPair{
		AccessToken:      doc.AccessToken,
		AccessExpiresAt:  doc.AccessExpiresAt,
		RefreshToken:     doc.RefreshToken,
		RefreshExpiresAt: doc.RefreshExpiresAt,
	}, nil
}

// SaveTokens upserts the shared GoCardless TokenPair into MongoDB.
func (s *MongoTokenStore) SaveTokens(ctx context.Context, tokens *TokenPair) error {
	if s == nil || s.coll == nil {
		return errors.New("gocardless: mongodb token store not initialized")
	}
	if tokens == nil {
		_, err := s.coll.DeleteOne(ctx, bson.M{"_id": s.docID})
		return err
	}
	doc := mongoTokenDocument{
		ID:               s.docID,
		AccessToken:      tokens.AccessToken,
		AccessExpiresAt:  tokens.AccessExpiresAt.UTC(),
		RefreshToken:     tokens.RefreshToken,
		RefreshExpiresAt: tokens.RefreshExpiresAt.UTC(),
		UpdatedAt:        time.Now().UTC(),
	}
	_, err := s.coll.ReplaceOne(ctx, bson.M{"_id": s.docID}, doc, options.Replace().SetUpsert(true))
	return err
}

// TokenStoreOptions holds the optional dependencies used by NewSelectableTokenStore.
type TokenStoreOptions struct {
	Backend TokenBackend
	JetStream nats.JetStreamContext
	MongoDB   *mongo.Database
}

// NewSelectableTokenStore returns a TokenStore according to opts.Backend ("nats", "mongo", or "memory").
// If the preferred backend is not available (e.g. nil JetStream or nil MongoDB), it falls back to the other
// available distributed store, or finally to NewMemoryTokenStore().
func NewSelectableTokenStore(opts TokenStoreOptions) (TokenStore, TokenBackend, error) {
	backend := opts.Backend
	if backend == "" {
		backend = TokenBackendNATS
	}

	switch backend {
	case TokenBackendMongo:
		if opts.MongoDB != nil {
			store, err := NewMongoTokenStore(opts.MongoDB)
			if err == nil {
				return store, TokenBackendMongo, nil
			}
			return nil, "", err
		}
		if opts.JetStream != nil {
			store, err := NewNATSTokenStore(opts.JetStream)
			if err == nil {
				return store, TokenBackendNATS, nil
			}
		}
	case TokenBackendNATS:
		if opts.JetStream != nil {
			store, err := NewNATSTokenStore(opts.JetStream)
			if err == nil {
				return store, TokenBackendNATS, nil
			}
			return nil, "", err
		}
		if opts.MongoDB != nil {
			store, err := NewMongoTokenStore(opts.MongoDB)
			if err == nil {
				return store, TokenBackendMongo, nil
			}
		}
	case TokenBackendMemory:
		return NewMemoryTokenStore(), TokenBackendMemory, nil
	}

	return NewMemoryTokenStore(), TokenBackendMemory, nil
}
