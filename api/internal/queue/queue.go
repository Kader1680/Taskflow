package queue

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// Queue names. "pending" is the work queue workers BLPOP from.
// "processing:<workerID>" lists exist on the worker side for crash
// recovery (see worker/internal/queue) -- the API only ever pushes here.
const PendingQueueKey = "taskflow:jobs:pending"

type Queue struct {
	client *redis.Client
}

func New(addr, password string) *Queue {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       0,
	})
	return &Queue{client: client}
}

func (q *Queue) Ping(ctx context.Context) error {
	return q.client.Ping(ctx).Err()
}

func (q *Queue) Close() error {
	return q.client.Close()
}

// Enqueue pushes a job ID onto the pending queue. Priority jobs go to the
// head of the list (LPUSH), normal jobs to the tail (RPUSH), giving a
// simple two-tier priority scheme without needing a sorted set.
func (q *Queue) Enqueue(ctx context.Context, jobID string, highPriority bool) error {
	if highPriority {
		return q.client.LPush(ctx, PendingQueueKey, jobID).Err()
	}
	return q.client.RPush(ctx, PendingQueueKey, jobID).Err()
}

// QueueDepth reports how many jobs are currently waiting. Useful for the
// stats dashboard and, later, for autoscaling decisions.
func (q *Queue) QueueDepth(ctx context.Context) (int64, error) {
	n, err := q.client.LLen(ctx, PendingQueueKey).Result()
	if err != nil {
		return 0, fmt.Errorf("checking queue depth: %w", err)
	}
	return n, nil
}
