package migrations

import (
	"go.laravel.com/ai"
	"go.laravel.com/db"
	"go.laravel.com/feature"
)

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_sessions_table", Run: createSessionsTable},
	{Name: "0001_01_01_000002_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000003_create_jobs_table", Run: createJobsTable},
	{Name: "0001_01_01_000004_create_features_table", Run: feature.CreateTable},
	{Name: "0001_01_01_000005_create_ai_tables", Run: ai.CreateTables},
	{Name: "0001_01_01_000006_create_password_reset_tokens_table", Run: createPasswordResetTokensTable},
	{Name: "0001_01_01_000007_create_passkeys_table", Run: createPasskeysTable},
	{Name: "0001_01_01_000008_create_notifications_table", Run: createNotificationsTable},
	{Name: "0001_01_01_000009_create_push_subscriptions_table", Run: createPushSubscriptionsTable},

	{Name: "2026_01_01_000001_create_platform_plans_table", Run: createPlatformPlansTable},
	{Name: "2026_01_01_000002_create_families_table", Run: createFamiliesTable},
	{Name: "2026_01_01_000003_create_family_categories_table", Run: createFamilyCategoriesTable},
	{Name: "2026_01_01_000004_add_family_columns_to_users_table", Run: addFamilyColumnsToUsersTable},
	{Name: "2026_01_01_000005_create_family_branches_table", Run: createFamilyBranchesTable},
	{Name: "2026_01_01_000006_create_family_roles_table", Run: createFamilyRolesTable},
	{Name: "2026_01_01_000007_create_family_members_table", Run: createFamilyMembersTable},
	{Name: "2026_01_01_000008_create_branch_memberships_table", Run: createBranchMembershipsTable},
	{Name: "2026_01_01_000009_create_family_membership_category_assignments_table", Run: createFamilyMembershipCategoryAssignmentsTable},
	{Name: "2026_01_01_000010_create_family_invitations_table", Run: createFamilyInvitationsTable},
	{Name: "2026_01_01_000011_create_households_table", Run: createHouseholdsTable},
	{Name: "2026_01_01_000012_create_household_memberships_table", Run: createHouseholdMembershipsTable},
	{Name: "2026_01_01_000013_create_family_goals_table", Run: createFamilyGoalsTable},

	{Name: "2026_01_01_000014_create_contributions_table", Run: createContributionsTable},
	{Name: "2026_01_01_000015_create_payment_batches_table", Run: createPaymentBatchesTable},
	{Name: "2026_01_01_000016_create_payments_table", Run: createPaymentsTable},
	{Name: "2026_01_01_000017_create_payment_receipt_deliveries_table", Run: createPaymentReceiptDeliveriesTable},
	{Name: "2026_01_01_000018_create_contribution_reminder_deliveries_table", Run: createContributionReminderDeliveriesTable},
	{Name: "2026_01_01_000019_create_fund_adjustments_table", Run: createFundAdjustmentsTable},
	{Name: "2026_01_01_000020_create_financial_reversals_table", Run: createFinancialReversalsTable},
	{Name: "2026_01_01_000021_create_audit_events_table", Run: createAuditEventsTable},

	{Name: "2026_01_01_000022_create_expense_categories_table", Run: createExpenseCategoriesTable},
	{Name: "2026_01_01_000023_create_expense_budgets_table", Run: createExpenseBudgetsTable},
	{Name: "2026_01_01_000024_create_expense_templates_table", Run: createExpenseTemplatesTable},
	{Name: "2026_01_01_000025_create_expense_requests_table", Run: createExpenseRequestsTable},
	{Name: "2026_01_01_000026_create_expenses_table", Run: createExpensesTable},
	{Name: "2026_01_01_000027_create_expense_approvals_table", Run: createExpenseApprovalsTable},
	{Name: "2026_01_01_000028_create_expense_documents_table", Run: createExpenseDocumentsTable},

	{Name: "2026_01_01_000029_create_campaigns_table", Run: createCampaignsTable},
	{Name: "2026_01_01_000030_create_campaign_obligations_table", Run: createCampaignObligationsTable},
	{Name: "2026_01_01_000031_create_campaign_obligation_waivers_table", Run: createCampaignObligationWaiversTable},
	{Name: "2026_01_01_000032_create_campaign_payment_allocations_table", Run: createCampaignPaymentAllocationsTable},
	{Name: "2026_01_01_000033_create_payment_proofs_table", Run: createPaymentProofsTable},
	{Name: "2026_01_01_000034_create_payment_disputes_table", Run: createPaymentDisputesTable},
	{Name: "2026_01_01_000035_create_payment_dispute_messages_table", Run: createPaymentDisputeMessagesTable},

	{Name: "2026_01_01_000036_create_paystack_transactions_table", Run: createPaystackTransactionsTable},
	{Name: "2026_01_01_000037_create_paystack_authorizations_table", Run: createPaystackAuthorizationsTable},
	{Name: "2026_01_01_000038_create_autopay_mandates_table", Run: createAutopayMandatesTable},
	{Name: "2026_01_01_000039_create_autopay_consent_events_table", Run: createAutopayConsentEventsTable},
	{Name: "2026_01_01_000040_create_autopay_attempts_table", Run: createAutopayAttemptsTable},

	{Name: "2026_01_01_000041_create_reconciliation_imports_table", Run: createReconciliationImportsTable},
	{Name: "2026_01_01_000042_create_bank_transactions_table", Run: createBankTransactionsTable},
	{Name: "2026_01_01_000043_create_reconciliation_links_table", Run: createReconciliationLinksTable},
	{Name: "2026_01_01_000044_create_reconciliation_periods_table", Run: createReconciliationPeriodsTable},
	{Name: "2026_01_01_000045_create_provider_settlement_groups_table", Run: createProviderSettlementGroupsTable},
	{Name: "2026_01_01_000046_create_provider_settlement_items_table", Run: createProviderSettlementItemsTable},

	{Name: "2026_01_01_000047_create_report_artifacts_table", Run: createReportArtifactsTable},
	{Name: "2026_01_01_000048_create_report_schedules_table", Run: createReportSchedulesTable},
	{Name: "2026_01_01_000049_create_report_deliveries_table", Run: createReportDeliveriesTable},

	{Name: "2026_01_01_000050_create_payment_risk_model_versions_table", Run: createPaymentRiskModelVersionsTable},
	{Name: "2026_01_01_000051_create_payment_risk_predictions_table", Run: createPaymentRiskPredictionsTable},
	{Name: "2026_01_01_000052_create_whatsapp_messages_table", Run: createWhatsAppMessagesTable},
	{Name: "2026_01_01_000053_create_ai_usage_events_table", Run: createAIUsageEventsTable},
	{Name: "2026_12_29_111938_create_whatsapp_assistant_links_table", Run: createWhatsappAssistantLinksTable},
	{Name: "2026_12_29_114816_add_pending_assistant_reply_to_whatsapp_messages_table", Run: addPendingAssistantReplyToWhatsappMessagesTable},
	{Name: "2026_12_29_115638_create_whatsapp_assistant_disconnects_table", Run: createWhatsappAssistantDisconnectsTable},
	{Name: "2026_12_29_130243_make_whatsapp_assistant_links_permanent", Run: makeWhatsappAssistantLinksPermanent},
	{Name: "2026_12_29_194045_create_whatsapp_transaction_grants_table", Run: createWhatsappTransactionGrantsTable},
	{Name: "2026_12_29_194048_add_pending_transaction_to_whatsapp_assistant_links_table", Run: addPendingTransactionToWhatsappAssistantLinksTable},
	{Name: "2026_12_29_212448_create_whatsapp_spoken_replies_table", Run: createWhatsappSpokenRepliesTable},
	{Name: "2026_12_30_061600_create_family_trial_welcomes_table", Run: createFamilyTrialWelcomesTable},
	{Name: "2026_12_30_201743_add_delivery_status_to_family_invitations_table", Run: addDeliveryStatusToFamilyInvitationsTable},
	{Name: "2027_01_01_093052_add_channel_to_ai_usage_events_table", Run: addChannelToAiUsageEventsTable},
	{Name: "2027_01_02_084206_backfill_gpt_transcribe_cost_estimates", Run: backfillGptTranscribeCostEstimates},
	{Name: "2027_01_02_110357_add_voice_note_id_to_ai_usage_events_table", Run: addVoiceNoteIDToAiUsageEventsTable},
}
