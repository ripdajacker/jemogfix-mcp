package ratelimit

import (
	"context"

	"golang.org/x/time/rate"
)

// Limiter is a thin wrapper around rate.Limiter for outbound requests.
type Limiter struct {
	l *rate.Limiter
}

// New returns a limiter allowing rps requests per second with the given burst.
func New(rps float64, burst int) *Limiter {
	if rps <= 0 {
		rps = 1
	}
	if burst < 1 {
		burst = 1
	}
	return &Limiter{l: rate.NewLimiter(rate.Limit(rps), burst)}
}

// Wait blocks until a request is allowed or the context is cancelled.
func (l *Limiter) Wait(ctx context.Context) error {
	return l.l.Wait(ctx)
}
