package routes

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/familymw"
	"app/features"
	"app/handlers/aichat"
	authhandlers "app/handlers/auth"
	"app/handlers/auth/registrations"
	"app/handlers/autopay"
	autopayauthorizations "app/handlers/autopay/authorizations"
	autopaymandates "app/handlers/autopay/mandates"
	"app/handlers/branches"
	branchactivation "app/handlers/branches/activation"
	branchmembers "app/handlers/branches/members"
	"app/handlers/campaigns"
	campaignactivation "app/handlers/campaigns/activation"
	campaigncancellation "app/handlers/campaigns/cancellation"
	campaignclosure "app/handlers/campaigns/closure"
	campaignpayments "app/handlers/campaigns/payments"
	campaignwaivers "app/handlers/campaigns/waivers"
	"app/handlers/changelog"
	"app/handlers/contributions"
	"app/handlers/dashboard"
	"app/handlers/disputes"
	"app/handlers/expenses"
	requestdecisions "app/handlers/expenses/requests/decisions"
	requestpayments "app/handlers/expenses/requests/payments"
	requestsubmissions "app/handlers/expenses/requests/submissions"
	expensereversals "app/handlers/expenses/reversals"
	templateactivation "app/handlers/expenses/templates/activation"
	"app/handlers/family"
	familyactivity "app/handlers/family/activity"
	"app/handlers/fundadjustments"
	adjustmentreversals "app/handlers/fundadjustments/reversals"
	"app/handlers/households"
	householdmembers "app/handlers/households/members"
	"app/handlers/inbox"
	"app/handlers/members"
	"app/handlers/notifications"
	"app/handlers/offlinesync"
	"app/handlers/pay"
	"app/handlers/paymentrisk"
	"app/handlers/payments"
	paymentdeliveryretries "app/handlers/payments/deliveryretries"
	paymentreceipts "app/handlers/payments/receipts"
	paymentreversals "app/handlers/payments/reversals"
	paymentreviews "app/handlers/payments/reviews"
	"app/handlers/platform"
	"app/handlers/proofs"
	"app/handlers/public"
	"app/handlers/reconciliation"
	"app/handlers/reports"
	"app/handlers/roles"
	"app/handlers/settings"
	"app/handlers/settings/webpushsubscriptions"
	"app/handlers/settings/whatsappassistant"
	"app/handlers/subscription"
	subscriptioncancellation "app/handlers/subscription/cancellation"
	subscriptionverification "app/handlers/subscription/verification"
	"app/plans"
)

func isFamilySlug(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-') {
			return false
		}
	}
	return true
}

func Web(route *routing.Router, cfg *config.Config) {
	// =========================================================================
	// Public Routes
	// =========================================================================
	route.Get("/", public.Welcome).Name("home")
	route.Get("/pricing", public.Pricing).Name("pricing")
	route.Get("/privacy", public.Privacy).Name("privacy")
	route.Get("/terms", public.Terms).Name("terms")
	route.Get("/data-deletion", public.DataDeletion).Name("data-deletion")

	route.Get("/invitations/{token}/accept", family.Accept).Name("invitations.accept")
	route.Get("/report-deliveries/{reportDelivery}", reports.Delivery).Name("reports.deliveries.download")
	route.Get("/.well-known/passkey-endpoints", authhandlers.PasskeyWellKnown).Name("well-known.passkeys")

	// =========================================================================
	// Guest Authentication Routes
	// =========================================================================
	route.Middleware(familymw.RedirectIfAuthenticated{}).Group(func(guest *routing.Router) {
		guest.Get("/login", authhandlers.Create).Name("login")
		guest.Middleware(middleware.ThrottlePerMinute(5)).Post("/login", authhandlers.Store)

		guest.Get("/register", registrations.Create).Name("register")
		guest.Post("/register", registrations.Store)

		guest.Get("/forgot-password", authhandlers.ShowForgotPassword).Name("password.request")
		guest.Post("/forgot-password", authhandlers.SendResetLink).Name("password.email")

		guest.Get("/reset-password/{token}", authhandlers.ShowResetPassword).Name("password.reset")
		guest.Post("/reset-password", authhandlers.ResetPassword).Name("password.update")

		guest.Get("/two-factor-challenge", authhandlers.TwoFactorCreate).Name("two-factor.login")
		guest.Middleware(middleware.ThrottlePerMinute(5)).Post("/two-factor-challenge", authhandlers.TwoFactorStore)

		guest.Middleware(middleware.ThrottlePerMinute(6)).Post("/passkeys/login/options", authhandlers.PasskeyLoginOptions).Name("passkeys.login.options")
		guest.Middleware(middleware.ThrottlePerMinute(6)).Post("/passkeys/login", authhandlers.PasskeyLoginStore).Name("passkeys.login")
	})

	// =========================================================================
	// Authenticated Routes
	// =========================================================================
	route.Middleware(auth.Authenticate{}).Group(func(authed *routing.Router) {
		authed.Get("/register/complete", registrations.Show).Name("register.complete")
		authed.Post("/logout", authhandlers.Destroy).Name("logout")

		authed.Get("/email/verify", authhandlers.VerifyEmailNotice).Name("verification.notice")
		authed.Get("/email/verify/{id}/{hash}", authhandlers.VerifyEmail).Name("verification.verify")
		authed.Middleware(middleware.ThrottlePerMinute(6)).Post("/email/verification-notification", authhandlers.ResendVerification).Name("verification.send")

		authed.Get("/user/confirm-password", authhandlers.ConfirmPasswordCreate).Name("password.confirm")
		authed.Post("/user/confirm-password", authhandlers.ConfirmPasswordStore).Name("password.confirmation")

		// Stop impersonating — accessible by the impersonated session without super admin middleware
		authed.Post("/platform/stop-impersonating", platform.StopImpersonating).Name("platform.stop-impersonating")

		// Settings
		authed.Redirect("/settings", "/settings/profile")
		authed.Get("/settings/profile", settings.ProfileEdit).Name("profile.edit")
		authed.Patch("/settings/profile", settings.ProfileUpdate).Name("profile.update")
		authed.Delete("/settings/profile", settings.ProfileDestroy).Name("profile.destroy")

		authed.Middleware(middleware.ThrottlePer(3, 5*time.Minute)).Post("/settings/whatsapp/send-code", settings.WhatsAppSendCode).Name("whatsapp.send-code")
		authed.Middleware(middleware.ThrottlePer(6, 5*time.Minute)).Post("/settings/whatsapp/verify", settings.WhatsAppVerify).Name("whatsapp.verify")
		authed.Delete("/settings/whatsapp", settings.WhatsAppDestroy).Name("whatsapp.destroy")
		authed.Get("/settings/whatsapp/assistant", whatsappassistant.Show).Name("whatsapp.assistant.show")
		authed.Middleware(middleware.ThrottlePer(3, 10*time.Minute)).Post("/settings/whatsapp/assistant", whatsappassistant.Store).Name("whatsapp.assistant.store")
		authed.Middleware(middleware.ThrottlePer(10, time.Minute)).Put("/settings/whatsapp/assistant", whatsappassistant.Update).Name("whatsapp.assistant.update")
		authed.Delete("/settings/whatsapp/assistant", whatsappassistant.Destroy).Name("whatsapp.assistant.destroy")

		authed.Get("/settings/web-push/subscription", webpushsubscriptions.Show).Name("web-push.subscription.show")
		authed.Middleware(middleware.ThrottlePerMinute(6)).Post("/settings/web-push/subscription", webpushsubscriptions.Store).Name("web-push.subscription.store")
		authed.Delete("/settings/web-push/subscription", webpushsubscriptions.Destroy).Name("web-push.subscription.destroy")

		authed.Post("/settings/families/{family}/switch", settings.FamilySwitch).Name("families.switch")

		authed.Middleware(middleware.ThrottlePerMinute(6)).Put("/settings/password", settings.UpdatePassword).Name("user-password.update")

		authed.Middleware(familymw.RequirePassword{}).Group(func(sec *routing.Router) {
			sec.Get("/settings/security", settings.SecurityEdit).Name("security.edit")
			sec.Post("/settings/two-factor", settings.EnableTwoFactor).Name("two-factor.enable")
			sec.Post("/settings/two-factor/confirm", settings.ConfirmTwoFactor).Name("two-factor.confirm")
			sec.Delete("/settings/two-factor", settings.DisableTwoFactor).Name("two-factor.disable")
			sec.Get("/settings/two-factor/recovery-codes", settings.RecoveryCodes).Name("two-factor.recovery-codes")
			sec.Post("/settings/two-factor/recovery-codes", settings.RegenerateRecoveryCodes).Name("two-factor.recovery-codes.regenerate")

			sec.Middleware(middleware.ThrottlePerMinute(6)).Post("/passkeys/register/options", authhandlers.PasskeyRegisterOptions).Name("passkeys.register.options")
			sec.Middleware(middleware.ThrottlePerMinute(6)).Post("/passkeys/register", authhandlers.PasskeyRegisterStore).Name("passkeys.register")
			sec.Delete("/passkeys/{passkey}", authhandlers.PasskeyDestroy).Name("passkeys.destroy")
		})

		authed.Get("/settings/appearance", settings.AppearanceEdit).Name("appearance.edit")

		// Legacy dashboard redirect
		authed.Middleware(auth.RequireVerifiedEmail{}).Get("/dashboard", public.LegacyDashboard).Name("legacy.dashboard")
	})

	// =========================================================================
	// Platform Super Admin Routes (/platform) — replaces Filament
	// =========================================================================
	route.Prefix("/platform").
		Name("platform.").
		Middleware(auth.Authenticate{}, auth.RequireVerifiedEmail{}, familymw.EnsurePlatformSuperAdmin{}).
		Group(func(p *routing.Router) {
			p.Get("/", platform.Dashboard).Name("dashboard")

			p.Get("/users", platform.UsersIndex).Name("users.index")
			p.Get("/users/export", func(*web.Request) *web.Response {
				return web.Redirect("/platform/users")
			}).Name("users.export")
			p.Get("/users/{user}", platform.UsersShow).Name("users.show")
			p.Post("/users/{user}/password-reset", platform.SendUserPasswordReset).Name("users.password-reset")
			p.Post("/users/{user}/impersonate", platform.Impersonate).Name("users.impersonate")

			p.Get("/families", platform.FamiliesIndex).Name("families.index")
			p.Get("/families/export", func(*web.Request) *web.Response {
				return web.Redirect("/platform/families")
			}).Name("families.export")
			p.Get("/families/{family}", platform.FamiliesShow).Name("families.show")
			p.Patch("/families/{family}/plan-override", platform.UpdatePlanOverride).Name("families.plan-override")
			p.Post("/families/{family}/archive", platform.Archive).Name("families.archive")
			p.Post("/families/{family}/restore", platform.Restore).Name("families.restore")
			p.Post("/families/{family}/suspend", platform.Suspend).Name("families.suspend")
			p.Post("/families/{family}/unsuspend", platform.Unsuspend).Name("families.unsuspend")
			p.Post("/families/{family}/legal-hold", platform.PlaceLegalHold).Name("families.legal-hold.place")
			p.Delete("/families/{family}/legal-hold", platform.ReleaseLegalHold).Name("families.legal-hold.release")

			p.Get("/plans", platform.PlansIndex).Name("plans.index")
			p.Get("/plans/create", platform.PlansCreate).Name("plans.create")
			p.Post("/plans", platform.PlansStore).Name("plans.store")
			p.Get("/plans/{plan}/edit", platform.PlansEdit).Name("plans.edit")
			p.Put("/plans/{plan}", platform.PlansUpdate).Name("plans.update")
			p.Post("/plans/{plan}/toggle-active", platform.PlansToggleActive).Name("plans.toggle-active")
			p.Delete("/plans/{plan}", platform.PlansDestroy).Name("plans.destroy")

			p.Get("/whatsapp", platform.WhatsAppIndex).Name("whatsapp.index")
			p.Get("/whatsapp/{message}", platform.WhatsAppShow).Name("whatsapp.show")

			p.Get("/ai-usage", platform.AiUsage).Name("ai-usage")

			p.Get("/feature-flags", platform.FeatureFlagsIndex).Name("feature-flags.index")
			p.Post("/feature-flags/{flag}/toggle", platform.FeatureFlagsToggle).Name("feature-flags.toggle")
			p.Post("/feature-flags/{flag}/activate", platform.FeatureFlagsActivate).Name("feature-flags.activate")
			p.Post("/feature-flags/{flag}/deactivate", platform.FeatureFlagsDeactivate).Name("feature-flags.deactivate")
			p.Post("/feature-flags/{flag}/users", platform.FeatureFlagsActivateUser).Name("feature-flags.users.activate")
			p.Delete("/feature-flags/{flag}/users/{user}", platform.FeatureFlagsDeactivateUser).Name("feature-flags.users.deactivate")
		})

	// =========================================================================
	// Family-Scoped Authenticated Routes
	// =========================================================================
	route.Prefix("/f/{current_family}").
		Where("current_family", isFamilySlug).
		Middleware(
			auth.Authenticate{},
			auth.RequireVerifiedEmail{},
			familymw.EnsureFamilyMember{},
			familymw.EnsureFamilyActive{},
		).
		Group(func(f *routing.Router) {
			f.Get("/activity", familyactivity.Index).Name("family.activity")
			f.Get("/get-started", family.OnboardingIndex).Name("family.onboarding")
			f.Patch("/get-started/reviews", family.OnboardingReview).Name("family.onboarding.review")
			f.Get("/goals", family.GoalIndex).Name("family.goals.index")
			f.Post("/goals", family.GoalStore).Name("family.goals.store")
			f.Put("/goals/{family_goal}", family.GoalUpdate).Name("family.goals.update")
			f.Patch("/goals/{family_goal}/archive", family.GoalArchive).Name("family.goals.archive")

			f.Post("/offline-sync", offlinesync.Store).Name("offline-sync.store")
			f.Get("/dashboard", dashboard.Index).Name("dashboard")

			// Notifications
			f.Get("/notifications", notifications.Index).Name("notifications.index")
			f.Put("/notifications/reminder-preferences", notifications.UpdateReminderPreferences).Name("notifications.reminder-preferences")
			f.Patch("/notifications/{notification}/read", notifications.MarkAsRead).Name("notifications.read")
			f.Post("/notifications/mark-all-read", notifications.MarkAllAsRead).Name("notifications.mark-all-read")

			// WhatsApp Inbox
			f.Middleware(familymw.EnsureFamilySubscription{Feature: plans.WhatsappMessaging}).Group(func(wa *routing.Router) {
				wa.Get("/inbox/whatsapp", inbox.Index).Name("inbox.whatsapp.index")
				wa.Where("phone", routing.Number).Get("/inbox/whatsapp/{phone}", inbox.Show).Name("inbox.whatsapp.show")
				wa.Where("phone", routing.Number).Middleware(middleware.ThrottlePerMinute(30)).Post("/inbox/whatsapp/{phone}/reply", inbox.Reply).Name("inbox.whatsapp.reply")
			})

			// AI Assistant (plan entitlement + global feature flag)
			f.Middleware(
				familymw.EnsureFamilySubscription{Feature: plans.AiAssistant},
				familymw.EnsureFeatureActive{Flag: features.AiAssistant},
			).Group(func(aiGroup *routing.Router) {
				aiGroup.Get("/ai", aichat.Index).Name("ai.index")
				aiGroup.Middleware(middleware.ThrottlePerMinute(30)).Post("/ai/chat", aichat.Stream).Name("ai.chat")
				aiGroup.Post("/ai/conversations/{conversation}/approve", aichat.Approve).Name("ai.conversations.approve")
				aiGroup.Middleware(middleware.ThrottlePerMinute(20)).Post("/ai/transcribe", aichat.Transcribe).Name("ai.transcribe")
				aiGroup.Patch("/ai/conversations/{conversation}", aichat.Rename).Name("ai.conversations.rename")
				aiGroup.Delete("/ai/conversations/{conversation}", aichat.Destroy).Name("ai.conversations.destroy")
			})

			// Changelog
			f.Get("/changelog", changelog.Index).Name("changelog")
			f.Post("/changelog/seen", changelog.Seen).Name("changelog.seen")

			// Members
			f.Middleware(familymw.EnsureFamilySubscription{}).Group(func(mem *routing.Router) {
				mem.Get("/members", members.Index).Name("members.index")
				mem.Get("/members/create", members.Create).Name("members.create")
				mem.Post("/members", members.Store).Name("members.store")
				mem.Get("/members/{member}", members.Show).Name("members.show")
				mem.Get("/members/{member}/edit", members.Edit).Name("members.edit")
				mem.Put("/members/{member}", members.Update).Name("members.update")
				mem.Patch("/members/{member}", members.Update)
				mem.Delete("/members/{member}", members.Destroy).Name("members.destroy")
				mem.Post("/members/{member}/restore", members.Restore).Name("members.restore")
			})

			// Contributions
			f.Get("/contributions", contributions.Index).Name("contributions.index")
			f.Get("/contributions/my", contributions.My).Name("contributions.my")
			f.Get("/contributions/my/statement", reports.Export).Name("contributions.my-statement")
			f.Post("/contributions/generate", contributions.Generate).Name("contributions.generate")
			f.Get("/contributions/{contribution}", contributions.Show).Name("contributions.show")
			f.Middleware(familymw.EnsureFamilySubscription{Feature: plans.EmailReminders}, middleware.ThrottlePerMinute(10)).
				Post("/contributions/{contribution}/email-reminder", contributions.SendEmailReminder).Name("contributions.email-reminder")
			f.Middleware(familymw.EnsureFamilySubscription{Feature: plans.WhatsappReminders}, middleware.ThrottlePerMinute(10)).
				Post("/contributions/{contribution}/whatsapp-reminder", contributions.SendWhatsAppReminder).Name("contributions.whatsapp-reminder")
			f.Middleware(familymw.EnsureFamilySubscription{Feature: plans.WebPushReminders}, middleware.ThrottlePerMinute(10)).
				Post("/contributions/{contribution}/web-push-reminder", contributions.SendWebPushReminder).Name("contributions.web-push-reminder")
			f.Middleware(middleware.ThrottlePerMinute(10)).
				Post("/reminder-deliveries/{delivery}/retry", contributions.RetryReminderDelivery).Name("reminder-deliveries.retry")

			// Payments
			f.Get("/payments", payments.Index).Name("payments.index")
			f.Get("/members/{member}/payments/create", payments.Create).Name("payments.create")
			f.Post("/payments", payments.Store).Name("payments.store")
			f.Post("/payments/review", paymentreviews.Store).Name("payments.review")
			f.Post("/payment-batches/{payment_batch}/reverse", paymentreversals.Store).Name("payment-batches.reverse")
			f.Get("/payment-batches/{payment_batch}/receipt", paymentreceipts.Show).Name("payment-batches.receipt")
			f.Middleware(middleware.ThrottlePerMinute(10)).
				Post("/payment-receipt-deliveries/{delivery}/retry", paymentdeliveryretries.Store).Name("payment-receipt-deliveries.retry")

			// Member Self-Pay (Paystack)
			f.Middleware(familymw.EnsureFamilySubscription{Feature: plans.OnlinePayments}).Group(func(pg *routing.Router) {
				pg.Get("/pay", pay.Show).Name("pay.index")
				pg.Post("/pay/initiate", pay.Initiate).Name("pay.initiate")
			})
			f.Get("/pay/callback", pay.Callback).Name("pay.callback")

			// Autopay
			f.Prefix("/pay/autopay").
				Name("pay.autopay.").
				Middleware(
					familymw.EnsureFamilySubscription{Feature: plans.Autopay},
					familymw.EnsureFeatureActive{Flag: features.PaystackAutopay},
				).
				Group(func(ap *routing.Router) {
					ap.Get("/", autopay.Index).Name("index")
					ap.Post("/", autopay.Store).Name("store")
					ap.Post("/{autopay_mandate}/pause", autopaymandates.Update(false)).Name("pause")
					ap.Post("/{autopay_mandate}/resume", autopaymandates.Update(true)).Name("resume")
					ap.Post("/{autopay_mandate}/revoke", autopaymandates.Destroy).Name("revoke")
					ap.Delete("/authorizations/{paystack_authorization}", autopayauthorizations.Destroy).Name("authorizations.revoke")
				})

			// Payment Proofs
			f.Prefix("/payment-proofs").
				Name("payment-proofs.").
				Middleware(familymw.EnsureFamilySubscription{Feature: plans.PaymentProofs}).
				Group(func(pr *routing.Router) {
					pr.Get("/", proofs.Index).Name("index")
					pr.Post("/", proofs.Store).Name("store")
					pr.Get("/{payment_proof}/download", proofs.Download).Name("download")
					pr.Post("/{payment_proof}/approve", proofs.Approve).Name("approve")
					pr.Post("/{payment_proof}/reject", proofs.Reject).Name("reject")
				})

			// Disputes
			f.Prefix("/disputes").
				Name("disputes.").
				Middleware(familymw.EnsureFamilySubscription{Feature: plans.Disputes}).
				Group(func(dp *routing.Router) {
					dp.Get("/", disputes.Index).Name("index")
					dp.Post("/", disputes.Store).Name("store")
					dp.Get("/{payment_dispute}", disputes.Show).Name("show")
					dp.Post("/{payment_dispute}/messages", disputes.Reply).Name("messages.store")
					dp.Post("/{payment_dispute}/resolve", disputes.Resolve).Name("resolve")
					dp.Post("/{payment_dispute}/reject", disputes.Reject).Name("reject")
				})

			// Subscription Management
			f.Get("/subscription", subscription.Index).Name("subscription.index")
			f.Post("/subscription/subscribe", subscription.Store).Name("subscription.subscribe")
			f.Get("/subscription/callback", subscriptionverification.Show).Name("subscription.callback")
			f.Post("/subscription/cancel", subscriptioncancellation.Store).Name("subscription.cancel")

			// Expenses, Budgets, Requests, Templates, Documents, Governance
			f.Get("/expense-budgets", expenses.BudgetIndex).Name("expense-budgets.index")
			f.Get("/expense-budgets/details", expenses.BudgetDetails).Name("expense-budgets.details")
			f.Get("/expense-budgets/preview", expenses.BudgetPreview).Name("expense-budgets.preview")
			f.Post("/expense-budgets", expenses.BudgetStore).Name("expense-budgets.store")
			f.Post("/expense-categories", expenses.BudgetStoreCategory).Name("expense-categories.store")

			f.Post("/expense-documents", expenses.DocumentStore).Name("expense-documents.store")
			f.Get("/expense-documents/{expense_document}/download", expenses.DocumentDownload).Name("expense-documents.download")
			f.Get("/expense-requests", expenses.RequestIndex).Name("expense-requests.index")
			f.Post("/expense-requests", expenses.RequestStore).Name("expense-requests.store")
			f.Post("/expense-requests/{expense_request}/submit", requestsubmissions.Store).Name("expense-requests.submit")
			f.Post("/expense-requests/{expense_request}/decision", requestdecisions.Store).Name("expense-requests.decision")
			f.Post("/expense-requests/{expense_request}/pay", requestpayments.Store).Name("expense-requests.pay")
			f.Get("/expense-templates", expenses.TemplateIndex).Name("expense-templates.index")
			f.Post("/expense-templates", expenses.TemplateStore).Name("expense-templates.store")
			f.Post("/expense-templates/{expense_template}/pause", templateactivation.Update(false)).Name("expense-templates.pause")
			f.Post("/expense-templates/{expense_template}/resume", templateactivation.Update(true)).Name("expense-templates.resume")
			f.Put("/financial-governance", expenses.GovernanceUpdate).Name("financial-governance.update")

			f.Get("/expenses", expenses.Index).Name("expenses.index")
			f.Get("/expenses/create", expenses.Create).Name("expenses.create")
			f.Post("/expenses", expenses.Store).Name("expenses.store")
			f.Post("/expenses/{expense}/reverse", expensereversals.Store).Name("expenses.reverse")

			// Fund Adjustments
			f.Get("/fund-adjustments", fundadjustments.Index).Name("fund-adjustments.index")
			f.Post("/fund-adjustments", fundadjustments.Store).Name("fund-adjustments.store")
			f.Post("/fund-adjustments/{fund_adjustment}/reverse", adjustmentreversals.Store).Name("fund-adjustments.reverse")

			// Reconciliation
			f.Prefix("/reconciliation").
				Name("reconciliation.").
				Middleware(familymw.EnsureFamilySubscription{Feature: plans.Reconciliation}).
				Group(func(rc *routing.Router) {
					rc.Get("/", reconciliation.Index).Name("index")
					rc.Post("/imports", reconciliation.ImportStore).Name("imports.store")
					rc.Post("/imports/{reconciliation_import}/commit", reconciliation.ImportCommit).Name("imports.commit")
					rc.Post("/transactions/{bank_transaction}/links", reconciliation.LinkStore).Name("links.store")
					rc.Delete("/links/{reconciliation_link}", reconciliation.LinkDestroy).Name("links.destroy")
					rc.Patch("/transactions/{bank_transaction}/status", reconciliation.TransactionStatusUpdate).Name("transactions.status")
					rc.Post("/periods", reconciliation.PeriodStore).Name("periods.store")
					rc.Post("/periods/{reconciliation_period}/close", reconciliation.PeriodClose).Name("periods.close")
					rc.Post("/periods/{reconciliation_period}/reopen", reconciliation.PeriodReopen).Name("periods.reopen")
					rc.Post("/settlements", reconciliation.SettlementStore).Name("settlements.store")
				})

			// Reports
			f.Prefix("/reports").
				Name("reports.").
				Middleware(familymw.EnsureFamilySubscription{Feature: plans.Reports}).
				Group(func(rp *routing.Router) {
					rp.Get("/", reports.Index).Name("index")
					rp.Get("/monthly", reports.Monthly).Name("monthly")
					rp.Get("/annual", reports.Annual).Name("annual")
					rp.Middleware(familymw.EnsureFamilySubscription{Feature: plans.Exports}).Get("/export", reports.Export).Name("export")
					rp.Get("/artifacts/{reportArtifact}", reports.ArtifactShow).Name("artifacts.show")
					rp.Post("/schedules", reports.ScheduleStore).Name("schedules.store")
					rp.Delete("/schedules/{reportSchedule}", reports.ScheduleDestroy).Name("schedules.destroy")
				})

			// Payment Risk — officer-only advisory predictions behind STRICT Reports entitlement + PredictiveAnalytics flag
			f.Prefix("/payment-risk").
				Name("payment-risk.").
				Middleware(
					familymw.EnsureFamilySubscription{Feature: plans.Reports, Strict: true},
					familymw.EnsureFeatureActive{Flag: features.PredictiveAnalytics},
				).
				Group(func(pr *routing.Router) {
					pr.Get("/", paymentrisk.Index).Name("index")
					pr.Post("/refresh", paymentrisk.Refresh).Name("refresh")
				})

			// Households
			f.Prefix("/households").Name("households.").Group(func(hh *routing.Router) {
				hh.Get("/", households.Index).Name("index")
				hh.Post("/", households.Store).Name("store")
				hh.Put("/{household}", households.Update).Name("update")
				hh.Put("/{household}/members", householdmembers.Update).Name("members.sync")
				hh.Post("/{household}/archive", households.Destroy).Name("archive")
			})

			// Branches
			f.Prefix("/branches").
				Name("branches.").
				Middleware(familymw.EnsureFamilySubscription{Feature: plans.Branches}).
				Group(func(br *routing.Router) {
					br.Get("/", branches.Index).Name("index")
					br.Post("/enable", branchactivation.Store).Name("enable")
					br.Post("/", branches.Store).Name("store")
					br.Put("/{branch}", branches.Update).Name("update")
					br.Post("/{branch}/archive", branches.Destroy).Name("archive")
					br.Post("/{branch}/members", branchmembers.Update).Name("members.sync")
				})

			// Custom Roles
			f.Prefix("/roles").
				Name("roles.").
				Middleware(familymw.EnsureFamilySubscription{Feature: plans.CustomRoles}).
				Group(func(rl *routing.Router) {
					rl.Get("/", roles.Index).Name("index")
					rl.Post("/", roles.Store).Name("store")
					rl.Put("/{family_role}", roles.Update).Name("update")
					rl.Delete("/{family_role}", roles.Destroy).Name("destroy")
					rl.Put("/members/{membership}/role", roles.AssignMember).Name("members.assign")
				})

			// Campaigns
			f.Prefix("/campaigns").
				Name("campaigns.").
				Middleware(familymw.EnsureFamilySubscription{Feature: plans.Campaigns}).
				Group(func(cp *routing.Router) {
					cp.Get("/", campaigns.Index).Name("index")
					cp.Post("/", campaigns.Store).Name("store")
					cp.Get("/{campaign}", campaigns.Show).Name("show")
					cp.Put("/{campaign}", campaigns.Update).Name("update")
					cp.Post("/{campaign}/activate", campaignactivation.Store).Name("activate")
					cp.Post("/{campaign}/close", campaignclosure.Store).Name("close")
					cp.Post("/{campaign}/cancel", campaigncancellation.Store).Name("cancel")
					cp.Post("/obligations/{campaign_obligation}/payments", campaignpayments.Store).Name("obligations.payments.store")
					cp.Post("/obligations/{campaign_obligation}/waivers", campaignwaivers.Store).Name("obligations.waivers.store")
				})

			// Family Settings, Archive & Invitations
			f.Prefix("/family").Name("family.").Group(func(fm *routing.Router) {
				fm.Get("/settings", family.SettingsEdit).Name("settings")
				fm.Put("/settings", family.SettingsUpdate).Name("settings.update")
				fm.Put("/reminder-settings", family.ReminderSettingsUpdate).Name("reminder-settings.update")
				fm.Post("/categories", family.CategoryStore).Name("categories.store")
				fm.Put("/categories/{category}", family.CategoryUpdate).Name("categories.update")
				fm.Delete("/categories/{category}", family.CategoryDestroy).Name("categories.destroy")
				fm.Get("/banks", family.Banks).Name("banks")
				fm.Get("/archive", family.ArchiveShow).Name("archive.show")
				fm.Post("/archive", family.ArchiveStore).Name("archive.store")
				fm.Post("/archive/restore", family.ArchiveRestore).Name("archive.restore")
				fm.Get("/archive/export", family.ArchiveExport).Name("archive.export")

				fm.Get("/invitations", family.InvitationIndex).Name("invitations")
				fm.Middleware(familymw.EnsureFamilySubscription{}).Post("/invitations", family.InvitationStore).Name("invitations.store")
				fm.Delete("/invitations/{invitation}", family.InvitationDestroy).Name("invitations.destroy")
			})
		})
}
