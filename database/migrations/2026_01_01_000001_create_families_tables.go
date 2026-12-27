package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createPlatformPlansTable(ctx context.Context) error {
	return schema.Create(ctx, "platform_plans", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug").Unique()
		table.Integer("price").Unsigned().Default(0)
		table.Integer("max_members").Unsigned().Nullable()
		table.String("paystack_plan_code").Nullable()
		table.JSON("features").Nullable()
		table.Boolean("is_active").Default(true)
		table.SmallInteger("sort_order").Unsigned().Default(0)
		table.Timestamps()
	})
}

func createFamiliesTable(ctx context.Context) error {
	return schema.Create(ctx, "families", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("slug").Unique()
		table.String("currency").Length(3).Default("NGN")
		table.TinyInteger("due_day").Unsigned().Default(28)
		table.String("bank_name").Nullable()
		table.String("account_name").Nullable()
		table.String("account_number").Nullable()
		table.String("bank_code").Nullable()
		table.String("paystack_subaccount_code").Nullable()
		table.String("paystack_customer_code").Nullable().Index()
		table.String("paystack_subscription_code").Nullable().Index()
		table.String("paystack_subscription_email_token").Nullable()
		table.String("subscription_status").Default("free")
		table.Timestamp("current_period_end").Nullable()
		table.ForeignID("platform_plan_id").Nullable().References("platform_plans").NullOnDelete()
		table.ForeignID("platform_plan_override_id").Nullable().References("platform_plans").RestrictOnDelete()
		table.Timestamp("trial_started_at").Nullable()
		table.Timestamp("trial_ends_at").Nullable()
		table.Timestamp("details_reviewed_at").Nullable()
		table.Timestamp("contribution_rules_reviewed_at").Nullable()
		table.Integer("max_members").Unsigned().Nullable()
		table.Timestamp("suspended_at").Nullable()
		table.Timestamp("archived_at").Nullable()
		table.ForeignID("archived_by").Nullable().References("users").NullOnDelete()
		table.Text("archive_reason").Nullable()
		table.Timestamp("purge_after").Nullable()
		table.Timestamp("legal_hold_at").Nullable()
		table.ForeignID("legal_hold_by").Nullable().References("users").NullOnDelete()
		table.Text("legal_hold_reason").Nullable()
		table.JSON("reminder_settings").Nullable()
		table.String("member_financial_visibility").Default("summary")
		table.Boolean("branches_enabled").Default(false)
		table.JSON("expense_approval_settings").Nullable()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Index("slug")
		table.Index("platform_plan_override_id")
		table.Index("archived_at", "purge_after")
		table.Index("purge_after", "legal_hold_at")
	})
}

func createFamilyCategoriesTable(ctx context.Context) error {
	return schema.Create(ctx, "family_categories", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.String("slug")
		table.Integer("monthly_amount").Unsigned()
		table.Integer("sort_order").Unsigned().Default(0)
		table.Timestamps()

		table.Unique("family_id", "slug")
		table.Index("family_id")
	})
}

// addFamilyColumnsToUsersTable adds circular foreign keys to users after families and family_categories exist.
func addFamilyColumnsToUsersTable(ctx context.Context) error {
	return schema.Alter(ctx, "users", func(table *schema.Blueprint) {
		table.ForeignID("family_id").Nullable().Constrained().CascadeOnDelete()
		table.ForeignID("current_family_id").Nullable().References("families").NullOnDelete()
		table.ForeignID("family_category_id").Nullable().References("family_categories").NullOnDelete()

		table.Index("family_id")
	})
}

func createFamilyBranchesTable(ctx context.Context) error {
	return schema.Create(ctx, "family_branches", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.String("name").Length(120)
		table.String("slug").Length(120)
		table.String("code").Length(32).Nullable()
		table.Boolean("is_head_office").Default(false)
		table.Timestamp("archived_at").Nullable()
		table.ForeignID("archived_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Unique("family_id", "slug")
		table.Index("family_id", "archived_at")
	})
}

func createFamilyRolesTable(ctx context.Context) error {
	return schema.Create(ctx, "family_roles", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.String("name").Length(80)
		table.String("slug").Length(80)
		table.Boolean("is_system").Default(false)
		table.String("system_key").Length(32).Nullable()
		table.Boolean("all_branches").Default(true)
		table.JSON("permissions")
		table.Timestamps()

		table.Unique("family_id", "slug")
		table.Unique("family_id", "system_key")
	})
}

func createFamilyMembersTable(ctx context.Context) error {
	return schema.Create(ctx, "family_members", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("user_id").Constrained().CascadeOnDelete()
		table.String("display_name").Nullable()
		table.String("role")
		table.ForeignID("family_role_id").Nullable().References("family_roles").NullOnDelete()
		table.String("category").Nullable()
		table.ForeignID("family_category_id").Nullable().References("family_categories").NullOnDelete()
		table.ForeignID("primary_branch_id").Nullable().References("family_branches").NullOnDelete()
		table.Timestamp("archived_at").Nullable()
		table.ForeignID("archived_by").Nullable().References("users").NullOnDelete()
		table.Text("archive_reason").Nullable()
		table.JSON("reminder_channels").Nullable()
		table.JSON("notification_preferences").Nullable()
		table.Timestamps()

		table.Unique("family_id", "user_id")
		table.Index("user_id", "family_id")
		table.Index("family_id", "role")
		table.Index("family_id", "archived_at")
		table.Index("family_id", "family_category_id", "archived_at").Name("family_members_category_active_index")
		table.Index("family_id", "family_role_id")
		table.Index("family_id", "primary_branch_id")
	})
}

func createBranchMembershipsTable(ctx context.Context) error {
	return schema.Create(ctx, "branch_memberships", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("branch_id").References("family_branches").CascadeOnDelete()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.Boolean("is_primary").Default(false)
		table.Boolean("is_branch_officer").Default(false)
		table.Timestamps()

		table.Unique("branch_id", "family_membership_id")
		table.Index("family_id", "family_membership_id")
	})
}

func createFamilyMembershipCategoryAssignmentsTable(ctx context.Context) error {
	return schema.Create(ctx, "family_membership_category_assignments", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.ForeignID("family_category_id").References("family_categories").RestrictOnDelete()
		table.ForeignID("assigned_by").Nullable().References("users").NullOnDelete()
		table.String("category_name")
		table.String("category_slug")
		table.Integer("monthly_amount")
		table.Date("effective_from")
		table.Date("effective_until").Nullable()
		table.Timestamps()

		table.Unique("family_membership_id", "effective_from").Name("membership_category_effective_unique")
		table.Index("family_membership_id", "effective_from", "effective_until").Name("membership_category_period_index")
		table.Index("family_category_id", "effective_from")
	})
}

func createFamilyInvitationsTable(ctx context.Context) error {
	return schema.Create(ctx, "family_invitations", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.String("email").Nullable()
		table.String("delivery_method").Default("email")
		table.String("whatsapp_phone").Nullable()
		table.String("role").Default("member")
		table.ForeignID("family_category_id").Nullable().References("family_categories").NullOnDelete()
		table.String("token").Length(64).Unique()
		table.ForeignID("invited_by").Nullable().References("users").NullOnDelete()
		table.Timestamp("accepted_at").Nullable()
		table.Timestamp("expires_at")
		table.Timestamps()

		table.Index("family_id", "email")
		table.Index("family_id", "whatsapp_phone")
		table.Index("token")
	})
}

func createHouseholdsTable(ctx context.Context) error {
	return schema.Create(ctx, "households", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.String("name")
		table.ForeignID("primary_payer_membership_id").Nullable().References("family_members").NullOnDelete()
		table.Timestamp("archived_at").Nullable()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.Timestamps()

		table.Unique("family_id", "name")
		table.Index("family_id", "archived_at")
	})
}

func createHouseholdMembershipsTable(ctx context.Context) error {
	return schema.Create(ctx, "household_memberships", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("household_id").References("households").CascadeOnDelete()
		table.ForeignID("family_membership_id").References("family_members").CascadeOnDelete()
		table.Timestamps()

		table.Unique("family_id", "family_membership_id")
		table.Unique("household_id", "family_membership_id")
	})
}

func createFamilyGoalsTable(ctx context.Context) error {
	return schema.Create(ctx, "family_goals", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("family_id").Constrained().CascadeOnDelete()
		table.ForeignID("created_by").Nullable().References("users").NullOnDelete()
		table.String("name").Length(120)
		table.Enum("measure", "net_savings", "contributions").Default("net_savings")
		table.BigInteger("target_amount").Unsigned()
		table.Date("starts_on")
		table.Date("deadline")
		table.Timestamp("archived_at").Nullable()
		table.UUID("idempotency_key")
		table.Timestamps()

		table.Unique("family_id", "idempotency_key")
		table.Index("family_id", "archived_at", "deadline")
	})
}
