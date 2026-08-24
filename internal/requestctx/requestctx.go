package requestctx

import "context"

type key int

const (
	requestIDKey key = iota
	principalKey
)

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func RequestID(ctx context.Context) string {
	v, _ := ctx.Value(requestIDKey).(string)
	return v
}

func WithPrincipal(ctx context.Context, principal any) context.Context {
	return context.WithValue(ctx, principalKey, principal)
}

func Principal(ctx context.Context) (any, bool) {
	v := ctx.Value(principalKey)
	return v, v != nil
}

func ForPersistence(ctx context.Context) context.Context {
	return context.WithoutCancel(ctx)
}
