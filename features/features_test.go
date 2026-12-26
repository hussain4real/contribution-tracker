package features_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/feature"
	"go.laravel.com/laraveltest"

	"app/features"
	"app/models"
)

func TestGlobalAndPerUserFeatureFlags(t *testing.T) {
	for _, store := range []string{"memory", "database"} {
		t.Run(store, func(t *testing.T) {
			client := laraveltest.New(t, laravel.Options{
				Drivers: []db.Driver{sqlite.Driver},
				Migrations: []db.Migration{
					{Name: "0001_01_01_000004_create_features_table", Run: feature.CreateTable},
				},
				Features: features.All,
			}, laraveltest.Env(map[string]string{
				"APP_ENV":       "testing",
				"DATABASE_URL":  "sqlite::memory:",
				"FEATURE_STORE": store,
			}), laraveltest.RefreshDatabase)

			ctx := client.Context()
			alice := &models.User{ID: 1}
			bob := &models.User{ID: 2}
			carol := &models.User{ID: 3}

			// Default off globally and per user.
			if got, err := features.IsGloballyActive(ctx, features.AiAssistant); err != nil || got {
				t.Fatalf("expected global off, got=%v err=%v", got, err)
			}
			if got, err := features.IsActiveForUser(ctx, alice, features.AiAssistant); err != nil || got {
				t.Fatalf("expected alice off, got=%v err=%v", got, err)
			}

			// Activate globally: existing cached user (alice) and unchecked user (bob) both become active.
			if err := features.ActivateForEveryone(ctx, features.AiAssistant); err != nil {
				t.Fatalf("ActivateForEveryone: %v", err)
			}
			if got, err := features.IsGloballyActive(ctx, features.AiAssistant); err != nil || !got {
				t.Fatalf("expected global on, got=%v err=%v", got, err)
			}
			if got, err := features.IsActiveForUser(ctx, alice, features.AiAssistant); err != nil || !got {
				t.Fatalf("expected alice on, got=%v err=%v", got, err)
			}
			if got, err := features.IsActiveForUser(ctx, bob, features.AiAssistant); err != nil || !got {
				t.Fatalf("expected bob on from global default, got=%v err=%v", got, err)
			}

			// Per-user override off for bob leaves alice and global active.
			if err := features.DeactivateForUser(ctx, bob, features.AiAssistant); err != nil {
				t.Fatalf("DeactivateForUser: %v", err)
			}
			if got, err := features.IsActiveForUser(ctx, bob, features.AiAssistant); err != nil || got {
				t.Fatalf("expected bob overridden off, got=%v err=%v", got, err)
			}
			if got, err := features.IsActiveForUser(ctx, alice, features.AiAssistant); err != nil || !got {
				t.Fatalf("expected alice still on, got=%v err=%v", got, err)
			}

			// Verify Summary counts on database store (memory store does not persist user rows to DB).
			if store == "database" {
				sum, err := features.Summary(ctx, features.AiAssistant)
				if err != nil {
					t.Fatalf("Summary: %v", err)
				}
				if !sum.GlobalActive || sum.ActiveOverrides != 1 || sum.InactiveOverrides != 1 || sum.TotalOverrides != 2 {
					t.Fatalf("unexpected summary: %+v", sum)
				}
			}

			// Deactivate globally: updates alice, bob, and unchecked carol.
			if err := features.DeactivateForEveryone(ctx, features.AiAssistant); err != nil {
				t.Fatalf("DeactivateForEveryone: %v", err)
			}
			if got, err := features.IsGloballyActive(ctx, features.AiAssistant); err != nil || got {
				t.Fatalf("expected global off, got=%v err=%v", got, err)
			}
			if got, err := features.IsActiveForUser(ctx, alice, features.AiAssistant); err != nil || got {
				t.Fatalf("expected alice off, got=%v err=%v", got, err)
			}
			if got, err := features.IsActiveForUser(ctx, carol, features.AiAssistant); err != nil || got {
				t.Fatalf("expected carol off, got=%v err=%v", got, err)
			}

			// Activate per-user override for carol while global stays off.
			if err := features.ActivateForUser(ctx, carol, features.AiAssistant); err != nil {
				t.Fatalf("ActivateForUser: %v", err)
			}
			if got, err := features.IsActiveForUser(ctx, carol, features.AiAssistant); err != nil || !got {
				t.Fatalf("expected carol overridden on, got=%v err=%v", got, err)
			}
			if got, err := features.IsGloballyActive(ctx, features.AiAssistant); err != nil || got {
				t.Fatalf("expected global still off, got=%v err=%v", got, err)
			}
		})
	}
}
