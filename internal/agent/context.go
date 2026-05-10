package agent

import "context"

type ctxKey string

const UserIDKey ctxKey = "userId"

func ContextWithUserID(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, UserIDKey, userID)
}
