package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type RedisLock struct {
	client *redis.Client
}

func NewRedisLock(client *redis.Client) *RedisLock {
	return &RedisLock{client: client}
}

func generateToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (r *RedisLock) AcquireLock(ctx context.Context, resourceKey string, ttl time.Duration) (string, error) {
	token := generateToken()

	ok, err := r.client.SetNX(ctx, resourceKey, token, ttl).Result()
	if err != nil {
		return "", fmt.Errorf("redis error: %w", err)
	}

	if !ok {
		return "", errors.New("lock already held")
	}

	return token, nil
}

func (r *RedisLock) ReleaseLock(ctx context.Context, resourceKey string, token string) error {
	script := `
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("del", KEYS[1])
		else
			return 0
		end
	`

	result, err := r.client.Eval(ctx, script, []string{resourceKey}, token).Result()
	if err != nil {
		return fmt.Errorf("failed to release lock: %w", err)
	}

	if result.(int64) == 0 {
		return errors.New("lock was not held or token mismatch")
	}

	return nil
}

func (r *RedisLock) RenewLock(ctx context.Context, resourceKey string, token string, ttl time.Duration) error {

	script := `
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("expire", KEYS[1], ARGV[2])
		else
			return 0
		end
	`

	result, err := r.client.Eval(ctx, script, []string{resourceKey}, token, int64(ttl.Seconds())).Result()
	if err != nil {
		return fmt.Errorf("failed to renew lock: %w", err)
	}

	if result.(int64) == 0 {
		return errors.New("lock was not held or token mismatch")
	}

	return nil
}

func (r *RedisLock) AcquireUserLock(ctx context.Context, userID uuid.UUID, ttl time.Duration) (string, error) {
	key := fmt.Sprintf("lock:user:%s:schedule", userID.String())
	return r.AcquireLock(ctx, key, ttl)
}

func (r *RedisLock) ReleaseUserLock(ctx context.Context, userID uuid.UUID, token string) error {
	key := fmt.Sprintf("lock:user:%s:schedule", userID.String())
	return r.ReleaseLock(ctx, key, token)
}

type RedisCache struct {
	client *redis.Client
}

func NewRedisCache(client *redis.Client) *RedisCache {
	return &RedisCache{client: client}
}

func (r *RedisCache) Get(ctx context.Context, key string) ([]byte, error) {
	val, err := r.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, errors.New("key not found")
	}
	if err != nil {
		return nil, err
	}
	return val, nil
}

func (r *RedisCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return r.client.Set(ctx, key, value, ttl).Err()
}

func (r *RedisCache) Delete(ctx context.Context, key string) error {
	return r.client.Del(ctx, key).Err()
}

func (r *RedisCache) InvalidateUserCache(ctx context.Context, userID uuid.UUID) error {
	pattern := fmt.Sprintf("user:%s:*", userID.String())

	var cursor uint64
	for {
		keys, nextCursor, err := r.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return err
		}

		if len(keys) > 0 {
			if err := r.client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}

	return nil
}

func NewRedisClient(addr, password string, db int) *redis.Client {
	return redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       db,
	})
}
