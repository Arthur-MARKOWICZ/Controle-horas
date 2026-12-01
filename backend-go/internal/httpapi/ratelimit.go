package httpapi

import (
	"strconv"
	"sync"
	"time"
)

// limiter is a fixed-window counter like @fastify/rate-limit's default LocalStore: the window
// starts on the first request of a key and resets after `window`.
type limiter struct {
	mutex  sync.Mutex
	window time.Duration
	max    int
	hits   map[string]*windowCount
	clock  func() time.Time
}

type windowCount struct {
	count int
	reset time.Time
}

func newLimiter(max int, window time.Duration, now func() time.Time) *limiter {
	if now == nil {
		now = time.Now
	}
	return &limiter{window: window, max: max, hits: map[string]*windowCount{}, clock: now}
}

func (l *limiter) allow(key string) (ok bool, retryAfter time.Duration) {
	now := l.clock()
	l.mutex.Lock()
	defer l.mutex.Unlock()
	current := l.hits[key]
	if current == nil || !now.Before(current.reset) {
		l.hits[key] = &windowCount{count: 1, reset: now.Add(l.window)}
		return true, 0
	}
	if current.count >= l.max {
		remaining := current.reset.Sub(now)
		if remaining < 0 {
			remaining = 0
		}
		return false, remaining
	}
	current.count++
	return true, 0
}

func authLimitKey(ip, routeURL, email string) string {
	return ip + "|" + routeURL + "|" + email
}

// msShort is the default `ms` package short format used by @fastify/rate-limit's 429 message
// ("15m", "1m", "500ms").
func msShort(duration time.Duration) string {
	if duration <= 0 {
		return "0ms"
	}
	ms := duration.Milliseconds()
	if ms >= 86_400_000 && ms%86_400_000 == 0 {
		return strconv.FormatInt(ms/86_400_000, 10) + "d"
	}
	if ms >= 3_600_000 && ms%3_600_000 == 0 {
		return strconv.FormatInt(ms/3_600_000, 10) + "h"
	}
	if ms >= 60_000 && ms%60_000 == 0 {
		return strconv.FormatInt(ms/60_000, 10) + "m"
	}
	if ms >= 1_000 && ms%1_000 == 0 {
		return strconv.FormatInt(ms/1_000, 10) + "s"
	}
	return strconv.FormatInt(ms, 10) + "ms"
}
