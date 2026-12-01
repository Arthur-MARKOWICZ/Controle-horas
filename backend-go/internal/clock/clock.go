// Package clock abstracts "now" so services can be tested at any instant.
//
// Services receive a Clock by constructor and never call time.Now() directly.
package clock

import (
	"sync"
	"time"
)

type Clock interface {
	Now() time.Time
}

// System is the production clock.
type System struct{}

func (System) Now() time.Time { return time.Now() }

type fixed struct{ instant time.Time }

func (f fixed) Now() time.Time { return f.instant }

// Fixed returns a clock that always reports instant.
func Fixed(instant time.Time) Clock { return fixed{instant: instant} }

// Fake is a settable clock for tests; safe for concurrent use.
type Fake struct {
	mutex   sync.Mutex
	instant time.Time
}

func NewFake(instant time.Time) *Fake { return &Fake{instant: instant} }

func (f *Fake) Now() time.Time {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.instant
}

func (f *Fake) Set(instant time.Time) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.instant = instant
}

func (f *Fake) Advance(duration time.Duration) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.instant = f.instant.Add(duration)
}
