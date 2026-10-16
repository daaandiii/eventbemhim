package platform

import "context"

type ctxKey int

const (
	ctxKeyRequestID ctxKey = iota + 1
	ctxKeyCorrelationID
)

// WithRequestID menyimpan request_id di context.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyRequestID, id)
}

// RequestIDFrom mengambil request_id dari context ("" bila tidak ada).
func RequestIDFrom(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyRequestID).(string)
	return v
}

// WithCorrelationID menyimpan correlation_id di context.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKeyCorrelationID, id)
}

// CorrelationIDFrom mengambil correlation_id dari context ("" bila tidak ada).
func CorrelationIDFrom(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyCorrelationID).(string)
	return v
}
