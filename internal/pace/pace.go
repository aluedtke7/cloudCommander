// Package pace spreads calls over time, because AWS refuses those above a limit
// that the whole account shares.
package pace

import (
	"context"
	"sync"
	"time"
)

// Each calls do for every number below n, each on its own. It starts the first
// ones at once, and pauses before each of the others. It begins no more of them
// once ctx has ended, and returns when all it has begun are done.
func Each(ctx context.Context, n, first int, pause time.Duration, do func(i int)) {
	var wg sync.WaitGroup
	defer wg.Wait()
	for i := range n {
		if i >= first {
			select {
			case <-time.After(pause):
			case <-ctx.Done():
				return
			}
		}
		wg.Go(func() { do(i) })
	}
}
