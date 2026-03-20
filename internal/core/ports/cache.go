package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type DistributedLock interface {
	AcquireLock(ctx context.Context, resourceKey string, ttl time.Duration) (string, error)
	ReleaseLock(ctx context.Context, resourceKey string, token string) error
	RenewLock(ctx context.Context, resourceKey string, token string, ttl time.Duration) error
	AcquireUserLock(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, error)
	ReleaseUserLock(ctx context.Context, userID uuid.UUID, token string) error
}

type Cache interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
	InvalidateUserCache(ctx context.Context, userID uuid.UUID) error
}
