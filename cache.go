package main

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	// staleFor is how long what was read is still used while Office does not answer.
	staleFor  = 24 * time.Hour
	maxHeld   = 1000
	loadLimit = 15 * time.Second
)

// cache keeps what is read of Office for each visit, by installation and key.
type cache[T any] struct {
	ttl   time.Duration
	group singleflight.Group
	mu    sync.Mutex
	held  map[[2]string]held[T]
}

type held[T any] struct {
	value T
	at    time.Time
}

func newCache[T any](ttl time.Duration) *cache[T] {
	return &cache[T]{ttl: ttl, held: map[[2]string]held[T]{}}
}

func (c *cache[T]) get(ctx context.Context, installation, key string, load func(context.Context) (T, error)) (T, error) {
	at := [2]string{installation, key}
	c.mu.Lock()
	h, ok := c.held[at]
	c.mu.Unlock()
	if ok && time.Since(h.at) < c.ttl {
		return h.value, nil
	}
	v, err, _ := c.group.Do(installation+"/"+key, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadLimit)
		defer cancel()
		v, err := load(ctx)
		if err == nil {
			c.put(installation, key, v)
		}
		return v, err
	})
	if err != nil && ok && time.Since(h.at) < staleFor {
		return h.value, nil
	}
	return v.(T), err
}

func (c *cache[T]) put(installation, key string, v T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.held) >= maxHeld {
		clear(c.held)
	}
	c.held[[2]string{installation, key}] = held[T]{v, time.Now()}
}

func (c *cache[T]) forget(installation string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for at := range c.held {
		if at[0] == installation {
			delete(c.held, at)
		}
	}
}
