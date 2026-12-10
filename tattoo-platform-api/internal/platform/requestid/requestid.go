// Package requestid carries the request id on a context.Context so code below the
// HTTP layer can log it. httpx sets it; httpx.RequestIDFrom is the usual way to read
// it. It is its own package because httpx imports the feature packages, so a feature
// importing httpx would be an import cycle.
package requestid

import "context"

type key struct{}

// With returns ctx carrying id.
func With(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, key{}, id)
}

// From returns the request id on ctx, or "" when there is none.
func From(ctx context.Context) string {
	id, _ := ctx.Value(key{}).(string)
	return id
}
