package gocardless

import (
	"context"
	"errors"
	"time"

	"github.com/nats-io/nats.go"
)

const (
	// DefaultTokenKVBucket is the NATS JetStream KeyValue bucket name for shared GoCardless tokens.
	DefaultTokenKVBucket = "finperk-tokens"
)

// natsKVBucket adapts nats.KeyValue to the KVBucket interface.
type natsKVBucket struct {
	kv nats.KeyValue
}

func (b *natsKVBucket) Get(_ context.Context, key string) ([]byte, error) {
	entry, err := b.kv.Get(key)
	if err != nil {
		if errors.Is(err, nats.ErrKeyNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return entry.Value(), nil
}

func (b *natsKVBucket) Put(_ context.Context, key string, data []byte) error {
	_, err := b.kv.Put(key, data)
	return err
}

// NewNATSTokenStore binds to or creates the "finperk-tokens" KeyValue bucket in NATS JetStream
// and returns a shared *KVTokenStore for GoCardless access/refresh tokens.
func NewNATSTokenStore(js nats.JetStreamContext) (*KVTokenStore, error) {
	kv, err := js.KeyValue(DefaultTokenKVBucket)
	if err != nil {
		kv, err = js.CreateKeyValue(&nats.KeyValueConfig{
			Bucket:      DefaultTokenKVBucket,
			Description: "Shared GoCardless PSD2 access and refresh tokens",
			TTL:         30 * 24 * time.Hour,
			Storage:     nats.FileStorage,
		})
		if err != nil {
			return nil, err
		}
	}
	return NewKVTokenStore(&natsKVBucket{kv: kv}, DefaultTokenKVKey), nil
}
