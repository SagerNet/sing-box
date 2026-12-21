package endpoint

import (
	"context"
	"time"
)

func StreamPing[T any](ctx context.Context, ping func() *T, send func(*T) error) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		result := ping()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		err := send(result)
		if err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return ctx.Err()
}
