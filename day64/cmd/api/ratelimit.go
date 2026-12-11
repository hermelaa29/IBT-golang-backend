package main

import (
	"context"
	"math"
	"net"
	"net/http"
	"sync"
	"time"
)

type clientBucket struct {
	tokens   float64
	lastSeen time.Time
}

// rateLimiter implements a per-client token bucket limiter with periodic stale-entry eviction.
type rateLimiter struct {
	mu      sync.Mutex
	clients map[string]*clientBucket
	rate    float64
	burst   float64
	ttl     time.Duration
	now     func() time.Time
}

func newRateLimiter(ratePerSec, burst float64, ttl time.Duration) *rateLimiter {
	return &rateLimiter{
		clients: make(map[string]*clientBucket),
		rate:    ratePerSec,
		burst:   burst,
		ttl:     ttl,
		now:     func() time.Time { return time.Now().UTC() },
	}
}

// allow checks whether ip has at least 1 token; if not, returns false and Retry-After seconds.
// The mutex is never held across downstream handler execution.
func (rl *rateLimiter) allow(ip string) (bool, int) {
	now := rl.now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	b, exists := rl.clients[ip]
	if !exists {
		rl.clients[ip] = &clientBucket{
			tokens:   rl.burst - 1,
			lastSeen: now,
		}
		return true, 0
	}

	elapsed := now.Sub(b.lastSeen).Seconds()
	if elapsed > 0 {
		b.tokens = math.Min(rl.burst, b.tokens+elapsed*rl.rate)
	}
	b.lastSeen = now

	if b.tokens >= 1 {
		b.tokens -= 1
		return true, 0
	}

	waitSec := int(math.Ceil((1.0 - b.tokens) / rl.rate))
	if waitSec < 1 {
		waitSec = 1
	}
	return false, waitSec
}

// sweep evicts client buckets that have been idle longer than rl.ttl.
func (rl *rateLimiter) sweep() {
	now := rl.now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	for ip, b := range rl.clients {
		if now.Sub(b.lastSeen) > rl.ttl {
			delete(rl.clients, ip)
		}
	}
}

// startSweep runs sweep periodically until ctx is cancelled.
func (rl *rateLimiter) startSweep(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				rl.sweep()
			}
		}
	}()
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		if r.RemoteAddr == "" {
			return "unknown"
		}
		return r.RemoteAddr
	}
	return host
}
