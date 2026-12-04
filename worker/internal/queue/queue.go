package queue

import (
	"context"
	"errors"

	"github.com/redis/go-redis/v9"
)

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

// Dequeue blocks (up to the context deadline/cancellation) waiting for a
// job ID to appear on the pending queue.
//
// NOTE, DELIBERATELY: this is a simple BLPOP. Once a job ID is popped off
// Redis, Redis's job is done -- if this process crashes between popping
// the ID and finishing the database update, the job is left in whatever
// DB state it was last written to, with nothing watching it. That is a
// real, common failure mode in queue-based systems, not an oversight.
func (q *Queue) Dequeue(ctx context.Context) (string, error) {
	result, err := q.client.BLPop(ctx, 0, PendingQueueKey).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", context.Canceled
		}
		return "", err
	}
	// BLPop returns [key, value]
	if len(result) != 2 {
		return "", errors.New("unexpected BLPOP result shape")
	}
	return result[1], nil
}

// Requeue pushes a job ID back onto the pending queue (used by the retry
// path inside the processing loop, e.g. after a transient failure that
// still has attempts remaining).
func (q *Queue) Requeue(ctx context.Context, jobID string) error {
	return q.client.RPush(ctx, PendingQueueKey, jobID).Err()
}
