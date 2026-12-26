package familymw

import (
	"context"

	"app/models"
)

type familyContextKey struct{}

type familyContextValue struct {
	family     *models.Family
	membership *models.FamilyMembership
}

// WithCurrentFamily returns a copy of ctx carrying the active family and membership.
func WithCurrentFamily(ctx context.Context, family *models.Family, membership *models.FamilyMembership) context.Context {
	return context.WithValue(ctx, familyContextKey{}, familyContextValue{
		family:     family,
		membership: membership,
	})
}

// CurrentFamily returns the active family bound to ctx, or nil if none is set.
func CurrentFamily(ctx context.Context) *models.Family {
	val, ok := ctx.Value(familyContextKey{}).(familyContextValue)
	if !ok {
		return nil
	}

	return val.family
}

// CurrentMembership returns the active family membership bound to ctx, or nil if none is set.
func CurrentMembership(ctx context.Context) *models.FamilyMembership {
	val, ok := ctx.Value(familyContextKey{}).(familyContextValue)
	if !ok {
		return nil
	}

	return val.membership
}
