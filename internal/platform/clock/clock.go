// Package clock provides the only time source the application may use, so that
// deterministic tests can control "now".
//
// It owns nothing. Every module may depend on it.
package clock

import "time"

// Clock reports the current time.
type Clock interface {
	Now() time.Time
	Since(t time.Time) time.Duration
}

// Real is the production clock.
type Real struct{}

func (Real) Now() time.Time { return time.Now().UTC() }

func (Real) Since(t time.Time) time.Duration { return time.Since(t) }

// Fake is a manually advanced clock for tests. It is not used by any binary.
type Fake struct {
	t time.Time
}

// NewFake returns a Fake clock starting at t (forced to UTC).
func NewFake(t time.Time) *Fake { return &Fake{t: t.UTC()} }

func (f *Fake) Now() time.Time { return f.t }

func (f *Fake) Since(t time.Time) time.Duration { return f.t.Sub(t) }

// Advance moves the fake clock forward.
func (f *Fake) Advance(d time.Duration) { f.t = f.t.Add(d) }

// Set moves the fake clock to an absolute time.
func (f *Fake) Set(t time.Time) { f.t = t.UTC() }

var (
	_ Clock = Real{}
	_ Clock = (*Fake)(nil)
)
