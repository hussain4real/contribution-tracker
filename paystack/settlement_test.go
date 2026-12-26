package paystack

import (
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"

	"app/models"
)

func TestCaptureReusableAuthorizationEncryptsOnCreateAndUpdate(t *testing.T) {
	conn, err := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	key := crypt.GenerateKey(crypt.AES256CBC)
	enc, err := crypt.New(key, crypt.AES256CBC)
	if err != nil {
		t.Fatalf("new encrypter: %v", err)
	}
	conn = conn.WithEncrypter(enc)
	ctx := conn.Context(t.Context())

	if err := conn.Schema().Create(ctx, "family_members", func(table *db.Blueprint) {
		table.ID()
		table.BigInteger("family_id")
		table.BigInteger("user_id")
		table.String("display_name").Nullable()
		table.String("role").Default("member")
		table.BigInteger("family_role_id").Nullable()
		table.String("category").Nullable()
		table.BigInteger("family_category_id").Nullable()
		table.BigInteger("primary_branch_id").Nullable()
		table.Timestamp("archived_at").Nullable()
		table.BigInteger("archived_by").Nullable()
		table.String("archive_reason").Nullable()
		table.Text("reminder_channels").Nullable()
		table.Text("notification_preferences").Nullable()
		table.Timestamps()
	}); err != nil {
		t.Fatalf("create family_members: %v", err)
	}

	if err := conn.Schema().Create(ctx, "paystack_authorizations", func(table *db.Blueprint) {
		table.ID()
		table.BigInteger("family_id")
		table.BigInteger("family_membership_id")
		table.BigInteger("user_id")
		table.Text("authorization_code_encrypted")
		table.String("authorization_email")
		table.String("signature").Nullable()
		table.String("card_type").Nullable()
		table.String("last4").Length(4).Nullable()
		table.String("exp_month").Length(2).Nullable()
		table.String("exp_year").Length(4).Nullable()
		table.String("bank").Nullable()
		table.String("channel").Default("card")
		table.Boolean("reusable").Default(true)
		table.Timestamp("revoked_at").Nullable()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
	}); err != nil {
		t.Fatalf("create paystack_authorizations: %v", err)
	}

	if err := db.Table("family_members").Insert(ctx, db.Values{
		"id":         10,
		"family_id":  1,
		"user_id":    2,
		"role":       "member",
		"created_at": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		"updated_at": time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("insert membership: %v", err)
	}

	family := &models.Family{ID: 1}
	member := &models.User{ID: 2, Email: "member@example.com"}
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

	readRaw := func() string {
		t.Helper()
		type rawRow struct {
			Code string `db:"authorization_code_encrypted"`
		}
		row, err := conn.SelectOne[rawRow](ctx, "SELECT authorization_code_encrypted FROM paystack_authorizations LIMIT 1")
		if err != nil {
			t.Fatalf("select raw authorization_code_encrypted: %v", err)
		}
		return row.Code
	}

	// Create path.
	const initialCode = "AUTH_initial_secret_123"
	if err := captureReusableAuthorization(ctx, family, member, map[string]any{
		"authorization": map[string]any{
			"reusable":           true,
			"authorization_code": initialCode,
			"signature":          "SIG_same",
			"channel":            "card",
			"last4":              "4081",
		},
	}, now); err != nil {
		t.Fatalf("captureReusableAuthorization create: %v", err)
	}

	rawCreated := readRaw()
	if rawCreated == initialCode {
		t.Fatalf("raw DB column stored plaintext code %q on create", rawCreated)
	}
	if decrypted, err := enc.DecryptString(rawCreated); err != nil || decrypted != initialCode {
		t.Fatalf("decrypt created column got %q err=%v, want %q", decrypted, err, initialCode)
	}

	// Update path (matching signature).
	const rotatedCode = "AUTH_rotated_secret_456"
	if err := captureReusableAuthorization(ctx, family, member, map[string]any{
		"authorization": map[string]any{
			"reusable":           true,
			"authorization_code": rotatedCode,
			"signature":          "SIG_same",
			"channel":            "card",
			"last4":              "4081",
		},
	}, now.Add(time.Hour)); err != nil {
		t.Fatalf("captureReusableAuthorization update: %v", err)
	}

	rawUpdated := readRaw()
	if rawUpdated == rotatedCode {
		t.Fatalf("raw DB column stored plaintext code %q on update", rawUpdated)
	}
	if decrypted, err := enc.DecryptString(rawUpdated); err != nil || decrypted != rotatedCode {
		t.Fatalf("decrypt updated column got %q err=%v, want %q", decrypted, err, rotatedCode)
	}

	loaded, err := model.Query[models.PaystackAuthorization]().First(ctx)
	if err != nil {
		t.Fatalf("load authorization via model: %v", err)
	}
	if loaded.AuthorizationCodeEncrypted.Value != rotatedCode {
		t.Fatalf("loaded decrypted value got %q, want %q", loaded.AuthorizationCodeEncrypted.Value, rotatedCode)
	}
}
