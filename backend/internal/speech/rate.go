package speech

import "context"

type rateKey struct{}

// MinRate and MaxRate bound the speaking rate a listener may choose
// [BFR-ACC-02].
const (
	MinRate = 0.6
	MaxRate = 1.6
)

// WithRate asks engines that support it to speak faster (>1) or slower (<1).
func WithRate(ctx context.Context, rate float64) context.Context {
	if rate <= 0 {
		return ctx
	}
	return context.WithValue(ctx, rateKey{}, max(MinRate, min(MaxRate, rate)))
}

// RateFrom returns the requested speaking rate, 1 when none was set.
func RateFrom(ctx context.Context) float64 {
	if r, ok := ctx.Value(rateKey{}).(float64); ok {
		return r
	}
	return 1
}
