package redis

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

func New(ctx context.Context, addr, password string) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     addr,
		Password: password,
		DB:       0,
	})

	for i := range 5 {
		if err := client.Ping(ctx).Err(); err == nil {
			slog.Info("redis connected")
			return client, nil
		} else {
			slog.Info("redis ping failed, retrying", "attempt", i+1, "err", err)
			time.Sleep(time.Duration(i+1) * 2 * time.Second)
		}
	}

	return nil, fmt.Errorf("redis unreachable after retries")
}
