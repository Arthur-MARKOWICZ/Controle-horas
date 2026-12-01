package httpapi

import (
	"testing"
	"time"
)

func TestMsShort(t *testing.T) {
	cases := map[time.Duration]string{
		15 * time.Minute:       "15m",
		time.Minute:            "1m",
		time.Second:            "1s",
		500 * time.Millisecond: "500ms",
		0:                      "0ms",
	}
	for duration, want := range cases {
		if got := msShort(duration); got != want {
			t.Errorf("msShort(%v)=%q want %q", duration, got, want)
		}
	}
}

func TestLimiter_FixedWindow(t *testing.T) {
	now := time.Date(2026, 7, 14, 12, 0, 0, 0, time.UTC)
	limiter := newLimiter(2, time.Minute, func() time.Time { return now })
	if ok, _ := limiter.allow("a"); !ok {
		t.Fatal("first")
	}
	if ok, _ := limiter.allow("a"); !ok {
		t.Fatal("second")
	}
	ok, retry := limiter.allow("a")
	if ok || retry != time.Minute {
		t.Fatalf("third: ok=%v retry=%v", ok, retry)
	}
	if ok, _ := limiter.allow("b"); !ok {
		t.Fatal("other key")
	}
	now = now.Add(time.Minute)
	if ok, _ := limiter.allow("a"); !ok {
		t.Fatal("window reset")
	}
}
