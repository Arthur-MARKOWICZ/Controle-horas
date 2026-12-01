package clock

import (
	"testing"
	"time"
)

func TestSystemReturnsCurrentTime(t *testing.T) {
	before := time.Now()
	now := System{}.Now()
	if now.Before(before) || now.After(time.Now()) {
		t.Fatalf("System.Now() = %v", now)
	}
}

func TestFixedAlwaysReturnsTheSameInstant(t *testing.T) {
	instant := time.Date(2026, 7, 14, 15, 0, 0, 0, time.UTC)
	clock := Fixed(instant)
	first := clock.Now()
	second := clock.Now()
	if !first.Equal(instant) || !second.Equal(instant) {
		t.Fatal("Fixed must not move")
	}
}

func TestFakeCanBeSetAndAdvanced(t *testing.T) {
	start := time.Date(2026, 7, 14, 11, 0, 0, 0, time.UTC)
	fake := NewFake(start)
	fake.Advance(90 * time.Minute)
	if want := start.Add(90 * time.Minute); !fake.Now().Equal(want) {
		t.Fatalf("Now() = %v want %v", fake.Now(), want)
	}
	other := time.Date(2026, 7, 15, 3, 0, 0, 0, time.UTC)
	fake.Set(other)
	if !fake.Now().Equal(other) {
		t.Fatalf("Now() = %v want %v", fake.Now(), other)
	}
	var _ Clock = fake
}
