package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// TaskCacher is the interface for task-list caching operations.
// It allows mock injection in unit tests.
type TaskCacher interface {
	SetTaskList(ctx context.Context, key string, data interface{}, ttl time.Duration) error
	GetTaskList(ctx context.Context, key string, dest interface{}) (bool, error)
	InvalidateTeamTasks(ctx context.Context, teamID uint64) error
}

// TaskCache wraps a Redis client and provides typed operations for task lists.
type TaskCache struct {
	client *redis.Client
}

func NewTaskCache(client *redis.Client) *TaskCache {
	return &TaskCache{client: client}
}

// SetTaskList serialises data as JSON and stores it under key with the given TTL.
func (c *TaskCache) SetTaskList(ctx context.Context, key string, data interface{}, ttl time.Duration) error {
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("cache set marshal %q: %w", key, err)
	}
	if err := c.client.Set(ctx, key, b, ttl).Err(); err != nil {
		return fmt.Errorf("cache set %q: %w", key, err)
	}
	return nil
}

// GetTaskList fetches the value at key and JSON-unmarshals it into dest.
// Returns (true, nil) on a hit, (false, nil) on a miss, (false, err) on error.
func (c *TaskCache) GetTaskList(ctx context.Context, key string, dest interface{}) (bool, error) {
	b, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, fmt.Errorf("cache get %q: %w", key, err)
	}
	if err := json.Unmarshal(b, dest); err != nil {
		return false, fmt.Errorf("cache get unmarshal %q: %w", key, err)
	}
	return true, nil
}

// InvalidateTeamTasks deletes every key matching "tasks:team:<teamID>:*" using
// a cursor-based SCAN loop to avoid blocking the Redis server.
func (c *TaskCache) InvalidateTeamTasks(ctx context.Context, teamID uint64) error {
	pattern := fmt.Sprintf("tasks:team:%d:*", teamID)
	var cursor uint64

	for {
		keys, nextCursor, err := c.client.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return fmt.Errorf("invalidate scan (team %d): %w", teamID, err)
		}

		if len(keys) > 0 {
			if err := c.client.Del(ctx, keys...).Err(); err != nil {
				return fmt.Errorf("invalidate del (team %d): %w", teamID, err)
			}
		}

		cursor = nextCursor
		if cursor == 0 {
			break
		}
	}
	return nil
}
