package seeders

import (
	"context"

	laravel "go.laravel.com"
)

var All = []laravel.Seeder{
	{Name: "platform_plans", Run: platformPlans},
	{Name: "database", Run: database, WithoutEvents: true},
}

func database(ctx context.Context) error {
	return laravel.CallSeeder(ctx, "platform_plans")
}
