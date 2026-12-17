package server

import (
	"context"
	"time"
)

const (
	tipMinDelay = time.Second
	tipMaxDelay = 30 * time.Second
)

// keepSubscribed forwards values from subscribe until ctx ends, calling it again
// each time its channel closes. The remote chaintracks client makes one connection
// per call, so without this a refused or dropped connection leaves the tip unset or
// stale until restart. The delay between calls doubles from minDelay to maxDelay and
// resets once a value arrives. Values are dropped if the reader is behind. The
// returned channel is closed only when ctx ends.
func keepSubscribed[T any](ctx context.Context, minDelay, maxDelay time.Duration, subscribe func(context.Context) <-chan T) <-chan T {
	out := make(chan T, 1)
	go func() {
		defer close(out)
		delay := minDelay
		for ctx.Err() == nil {
			for value := range subscribe(ctx) {
				delay = minDelay
				select {
				case out <- value:
				default:
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
			delay = min(delay*2, maxDelay)
		}
	}()
	return out
}
