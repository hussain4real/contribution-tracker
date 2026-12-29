type Param = string | number;

function fam(slug: string, path = ''): string {
    return `/f/${encodeURIComponent(slug)}${path}`;
}

function withQuery(path: string, query?: Record<string, string | number | boolean | null | undefined>): string {
    if (!query) return path;
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(query)) {
        if (value !== undefined && value !== null && value !== '') {
            params.set(key, String(value));
        }
    }
    const qs = params.toString();
    return qs ? `${path}?${qs}` : path;
}

/**
 * Typed URL builders covering every route defined in routes/web.go.
 * All family-scoped routes are prefixed with `/f/${slug}/...`.
 */
export const routes = {
    withQuery,

    // Public
    home: () => '/',
    pricing: () => '/pricing',
    privacy: () => '/privacy',
    terms: () => '/terms',
    dataDeletion: () => '/data-deletion',
    invitations: {
        accept: (token: string) => `/invitations/${encodeURIComponent(token)}/accept`,
    },
    reportDeliveries: {
        download: (id: Param) => `/report-deliveries/${id}`,
    },
    wellKnown: {
        passkeys: () => '/.well-known/passkey-endpoints',
    },

    // Guest Auth
    login: () => '/login',
    register: () => '/register',
    registrationComplete: () => '/register/complete',
    password: {
        request: () => '/forgot-password',
        email: () => '/forgot-password',
        reset: (token: string) => `/reset-password/${encodeURIComponent(token)}`,
        update: () => '/reset-password',
        confirm: () => '/user/confirm-password',
    },
    twoFactor: {
        login: () => '/two-factor-challenge',
    },
    passkeys: {
        loginOptions: () => '/passkeys/login/options',
        login: () => '/passkeys/login',
        registerOptions: () => '/passkeys/register/options',
        register: () => '/passkeys/register',
        destroy: (id: Param) => `/passkeys/${id}`,
    },

    // Authenticated Core
    logout: () => '/logout',
    legacyDashboard: () => '/dashboard',
    verification: {
        notice: () => '/email/verify',
        verify: (id: Param, hash: string) => `/email/verify/${id}/${encodeURIComponent(hash)}`,
        send: () => '/email/verification-notification',
    },

    // Settings
    settings: {
        index: () => '/settings',
        profile: {
            edit: () => '/settings/profile',
            update: () => '/settings/profile',
            destroy: () => '/settings/profile',
        },
        whatsapp: {
            assistant: () => '/settings/whatsapp/assistant',
            sendCode: () => '/settings/whatsapp/send-code',
            verify: () => '/settings/whatsapp/verify',
            destroy: () => '/settings/whatsapp',
        },
        webPush: {
            subscription: () => '/settings/web-push/subscription',
        },
        families: {
            switch: (slug: string) => `/settings/families/${encodeURIComponent(slug)}/switch`,
        },
        security: {
            edit: () => '/settings/security',
            passwordUpdate: () => '/settings/password',
            twoFactorEnable: () => '/settings/two-factor',
            twoFactorConfirm: () => '/settings/two-factor/confirm',
            twoFactorDisable: () => '/settings/two-factor',
            recoveryCodes: () => '/settings/two-factor/recovery-codes',
            recoveryCodesRegenerate: () => '/settings/two-factor/recovery-codes',
        },
        appearance: {
            edit: () => '/settings/appearance',
        },
    },

    // Platform Super Admin (/platform)
    platform: {
        dashboard: () => '/platform',
        stopImpersonating: () => '/platform/stop-impersonating',
        users: {
            index: () => '/platform/users',
            show: (id: Param) => `/platform/users/${id}`,
            export: () => '/platform/users/export',
            passwordReset: (id: Param) => `/platform/users/${id}/password-reset`,
            impersonate: (id: Param) => `/platform/users/${id}/impersonate`,
        },
        families: {
            index: () => '/platform/families',
            show: (id: Param) => `/platform/families/${id}`,
            export: () => '/platform/families/export',
            planOverride: (id: Param) => `/platform/families/${id}/plan-override`,
            archive: (id: Param) => `/platform/families/${id}/archive`,
            restore: (id: Param) => `/platform/families/${id}/restore`,
            suspend: (id: Param) => `/platform/families/${id}/suspend`,
            unsuspend: (id: Param) => `/platform/families/${id}/unsuspend`,
            legalHoldPlace: (id: Param) => `/platform/families/${id}/legal-hold`,
            legalHoldRelease: (id: Param) => `/platform/families/${id}/legal-hold`,
        },
        plans: {
            index: () => '/platform/plans',
            create: () => '/platform/plans/create',
            store: () => '/platform/plans',
            edit: (id: Param) => `/platform/plans/${id}/edit`,
            update: (id: Param) => `/platform/plans/${id}`,
            toggleActive: (id: Param) => `/platform/plans/${id}/toggle-active`,
            destroy: (id: Param) => `/platform/plans/${id}`,
        },
        whatsapp: {
            index: () => '/platform/whatsapp',
            show: (id: Param) => `/platform/whatsapp/${id}`,
        },
        aiUsage: () => '/platform/ai-usage',
        featureFlags: {
            index: () => '/platform/feature-flags',
            toggle: (flag: string) => `/platform/feature-flags/${encodeURIComponent(flag)}/toggle`,
            activate: (flag: string) => `/platform/feature-flags/${encodeURIComponent(flag)}/activate`,
            deactivate: (flag: string) => `/platform/feature-flags/${encodeURIComponent(flag)}/deactivate`,
            activateUser: (flag: string) => `/platform/feature-flags/${encodeURIComponent(flag)}/users`,
            deactivateUser: (flag: string, userId: Param) =>
                `/platform/feature-flags/${encodeURIComponent(flag)}/users/${encodeURIComponent(String(userId))}`,
        },
    },

    // Family-scoped routes (/f/{slug}/...)
    family: {
        dashboard: (slug: string) => fam(slug, '/dashboard'),
        activity: (slug: string) => fam(slug, '/activity'),
        onboarding: (slug: string) => fam(slug, '/get-started'),
        onboardingReview: (slug: string) => fam(slug, '/get-started/reviews'),
        offlineSync: (slug: string) => fam(slug, '/offline-sync'),
        changelog: (slug: string) => fam(slug, '/changelog'),
        changelogSeen: (slug: string) => fam(slug, '/changelog/seen'),

        goals: {
            index: (slug: string) => fam(slug, '/goals'),
            store: (slug: string) => fam(slug, '/goals'),
            update: (slug: string, goalId: Param) => fam(slug, `/goals/${goalId}`),
            archive: (slug: string, goalId: Param) => fam(slug, `/goals/${goalId}/archive`),
        },

        notifications: {
            index: (slug: string) => fam(slug, '/notifications'),
            reminderPreferences: (slug: string) => fam(slug, '/notifications/reminder-preferences'),
            read: (slug: string, notificationId: Param) => fam(slug, `/notifications/${notificationId}/read`),
            markAllRead: (slug: string) => fam(slug, '/notifications/mark-all-read'),
        },

        inbox: {
            whatsapp: {
                index: (slug: string) => fam(slug, '/inbox/whatsapp'),
                show: (slug: string, phone: Param) => fam(slug, `/inbox/whatsapp/${encodeURIComponent(String(phone))}`),
                reply: (slug: string, phone: Param) =>
                    fam(slug, `/inbox/whatsapp/${encodeURIComponent(String(phone))}/reply`),
            },
        },

        ai: {
            index: (slug: string) => fam(slug, '/ai'),
            chat: (slug: string) => fam(slug, '/ai/chat'),
            transcribe: (slug: string) => fam(slug, '/ai/transcribe'),
            conversationApprove: (slug: string, conversationId: Param) =>
                fam(slug, `/ai/conversations/${conversationId}/approve`),
            conversationRename: (slug: string, conversationId: Param) =>
                fam(slug, `/ai/conversations/${conversationId}`),
            conversationDestroy: (slug: string, conversationId: Param) =>
                fam(slug, `/ai/conversations/${conversationId}`),
        },

        members: {
            index: (slug: string) => fam(slug, '/members'),
            create: (slug: string) => fam(slug, '/members/create'),
            store: (slug: string) => fam(slug, '/members'),
            show: (slug: string, memberId: Param) => fam(slug, `/members/${memberId}`),
            edit: (slug: string, memberId: Param) => fam(slug, `/members/${memberId}/edit`),
            update: (slug: string, memberId: Param) => fam(slug, `/members/${memberId}`),
            destroy: (slug: string, memberId: Param) => fam(slug, `/members/${memberId}`),
            restore: (slug: string, memberId: Param) => fam(slug, `/members/${memberId}/restore`),
        },

        contributions: {
            index: (slug: string) => fam(slug, '/contributions'),
            my: (slug: string) => fam(slug, '/contributions/my'),
            myStatement: (slug: string) => fam(slug, '/contributions/my/statement'),
            generate: (slug: string) => fam(slug, '/contributions/generate'),
            show: (slug: string, contributionId: Param) => fam(slug, `/contributions/${contributionId}`),
            emailReminder: (slug: string, contributionId: Param) =>
                fam(slug, `/contributions/${contributionId}/email-reminder`),
            whatsappReminder: (slug: string, contributionId: Param) =>
                fam(slug, `/contributions/${contributionId}/whatsapp-reminder`),
            webPushReminder: (slug: string, contributionId: Param) =>
                fam(slug, `/contributions/${contributionId}/web-push-reminder`),
            retryReminderDelivery: (slug: string, deliveryId: Param) =>
                fam(slug, `/reminder-deliveries/${deliveryId}/retry`),
        },

        payments: {
            index: (slug: string) => fam(slug, '/payments'),
            createForMember: (slug: string, memberId: Param) => fam(slug, `/members/${memberId}/payments/create`),
            store: (slug: string) => fam(slug, '/payments'),
            review: (slug: string) => fam(slug, '/payments/review'),
            reverseBatch: (slug: string, batchId: Param) => fam(slug, `/payment-batches/${batchId}/reverse`),
            receipt: (slug: string, batchId: Param) => fam(slug, `/payment-batches/${batchId}/receipt`),
            retryReceiptDelivery: (slug: string, deliveryId: Param) =>
                fam(slug, `/payment-receipt-deliveries/${deliveryId}/retry`),
        },

        pay: {
            index: (slug: string) => fam(slug, '/pay'),
            initiate: (slug: string) => fam(slug, '/pay/initiate'),
            callback: (slug: string) => fam(slug, '/pay/callback'),
            autopay: {
                index: (slug: string) => fam(slug, '/pay/autopay'),
                store: (slug: string) => fam(slug, '/pay/autopay'),
                pause: (slug: string, mandateId: Param) => fam(slug, `/pay/autopay/${mandateId}/pause`),
                resume: (slug: string, mandateId: Param) => fam(slug, `/pay/autopay/${mandateId}/resume`),
                revoke: (slug: string, mandateId: Param) => fam(slug, `/pay/autopay/${mandateId}/revoke`),
                revokeAuthorization: (slug: string, authId: Param) =>
                    fam(slug, `/pay/autopay/authorizations/${authId}`),
            },
        },

        proofs: {
            index: (slug: string) => fam(slug, '/payment-proofs'),
            store: (slug: string) => fam(slug, '/payment-proofs'),
            download: (slug: string, proofId: Param) => fam(slug, `/payment-proofs/${proofId}/download`),
            approve: (slug: string, proofId: Param) => fam(slug, `/payment-proofs/${proofId}/approve`),
            reject: (slug: string, proofId: Param) => fam(slug, `/payment-proofs/${proofId}/reject`),
        },

        disputes: {
            index: (slug: string) => fam(slug, '/disputes'),
            store: (slug: string) => fam(slug, '/disputes'),
            show: (slug: string, disputeId: Param) => fam(slug, `/disputes/${disputeId}`),
            reply: (slug: string, disputeId: Param) => fam(slug, `/disputes/${disputeId}/messages`),
            resolve: (slug: string, disputeId: Param) => fam(slug, `/disputes/${disputeId}/resolve`),
            reject: (slug: string, disputeId: Param) => fam(slug, `/disputes/${disputeId}/reject`),
        },

        subscription: {
            index: (slug: string) => fam(slug, '/subscription'),
            subscribe: (slug: string) => fam(slug, '/subscription/subscribe'),
            callback: (slug: string) => fam(slug, '/subscription/callback'),
            cancel: (slug: string) => fam(slug, '/subscription/cancel'),
        },

        expenses: {
            index: (slug: string) => fam(slug, '/expenses'),
            create: (slug: string) => fam(slug, '/expenses/create'),
            store: (slug: string) => fam(slug, '/expenses'),
            reverse: (slug: string, expenseId: Param) => fam(slug, `/expenses/${expenseId}/reverse`),
        },

        expenseBudgets: {
            index: (slug: string) => fam(slug, '/expense-budgets'),
            details: (slug: string) => fam(slug, '/expense-budgets/details'),
            preview: (slug: string) => fam(slug, '/expense-budgets/preview'),
            store: (slug: string) => fam(slug, '/expense-budgets'),
        },

        expenseCategories: {
            store: (slug: string) => fam(slug, '/expense-categories'),
        },

        expenseDocuments: {
            store: (slug: string) => fam(slug, '/expense-documents'),
            download: (slug: string, docId: Param) => fam(slug, `/expense-documents/${docId}/download`),
        },

        expenseRequests: {
            index: (slug: string) => fam(slug, '/expense-requests'),
            store: (slug: string) => fam(slug, '/expense-requests'),
            submit: (slug: string, reqId: Param) => fam(slug, `/expense-requests/${reqId}/submit`),
            decision: (slug: string, reqId: Param) => fam(slug, `/expense-requests/${reqId}/decision`),
            pay: (slug: string, reqId: Param) => fam(slug, `/expense-requests/${reqId}/pay`),
        },

        expenseTemplates: {
            index: (slug: string) => fam(slug, '/expense-templates'),
            store: (slug: string) => fam(slug, '/expense-templates'),
            pause: (slug: string, templateId: Param) => fam(slug, `/expense-templates/${templateId}/pause`),
            resume: (slug: string, templateId: Param) => fam(slug, `/expense-templates/${templateId}/resume`),
        },

        financialGovernance: {
            update: (slug: string) => fam(slug, '/financial-governance'),
        },

        fundAdjustments: {
            index: (slug: string) => fam(slug, '/fund-adjustments'),
            store: (slug: string) => fam(slug, '/fund-adjustments'),
            reverse: (slug: string, adjustmentId: Param) => fam(slug, `/fund-adjustments/${adjustmentId}/reverse`),
        },

        reconciliation: {
            index: (slug: string) => fam(slug, '/reconciliation'),
            importStore: (slug: string) => fam(slug, '/reconciliation/imports'),
            importCommit: (slug: string, importId: Param) => fam(slug, `/reconciliation/imports/${importId}/commit`),
            linkStore: (slug: string, txId: Param) => fam(slug, `/reconciliation/transactions/${txId}/links`),
            linkDestroy: (slug: string, linkId: Param) => fam(slug, `/reconciliation/links/${linkId}`),
            transactionStatus: (slug: string, txId: Param) => fam(slug, `/reconciliation/transactions/${txId}/status`),
            periodStore: (slug: string) => fam(slug, '/reconciliation/periods'),
            periodClose: (slug: string, periodId: Param) => fam(slug, `/reconciliation/periods/${periodId}/close`),
            periodReopen: (slug: string, periodId: Param) => fam(slug, `/reconciliation/periods/${periodId}/reopen`),
            settlementStore: (slug: string) => fam(slug, '/reconciliation/settlements'),
        },

        reports: {
            index: (slug: string) => fam(slug, '/reports'),
            monthly: (slug: string) => fam(slug, '/reports/monthly'),
            annual: (slug: string) => fam(slug, '/reports/annual'),
            export: (slug: string) => fam(slug, '/reports/export'),
            artifactShow: (slug: string, artifactId: Param) => fam(slug, `/reports/artifacts/${artifactId}`),
            scheduleStore: (slug: string) => fam(slug, '/reports/schedules'),
            scheduleDestroy: (slug: string, scheduleId: Param) => fam(slug, `/reports/schedules/${scheduleId}`),
        },

        paymentRisk: {
            index: (slug: string) => fam(slug, '/payment-risk'),
            refresh: (slug: string) => fam(slug, '/payment-risk/refresh'),
        },

        households: {
            index: (slug: string) => fam(slug, '/households'),
            store: (slug: string) => fam(slug, '/households'),
            update: (slug: string, householdId: Param) => fam(slug, `/households/${householdId}`),
            syncMembers: (slug: string, householdId: Param) => fam(slug, `/households/${householdId}/members`),
            archive: (slug: string, householdId: Param) => fam(slug, `/households/${householdId}/archive`),
        },

        branches: {
            index: (slug: string) => fam(slug, '/branches'),
            enable: (slug: string) => fam(slug, '/branches/enable'),
            store: (slug: string) => fam(slug, '/branches'),
            update: (slug: string, branchId: Param) => fam(slug, `/branches/${branchId}`),
            archive: (slug: string, branchId: Param) => fam(slug, `/branches/${branchId}/archive`),
            syncMembers: (slug: string, branchId: Param) => fam(slug, `/branches/${branchId}/members`),
        },

        roles: {
            index: (slug: string) => fam(slug, '/roles'),
            store: (slug: string) => fam(slug, '/roles'),
            update: (slug: string, roleId: Param) => fam(slug, `/roles/${roleId}`),
            destroy: (slug: string, roleId: Param) => fam(slug, `/roles/${roleId}`),
            assignMember: (slug: string, membershipId: Param) => fam(slug, `/roles/members/${membershipId}/role`),
        },

        campaigns: {
            index: (slug: string) => fam(slug, '/campaigns'),
            store: (slug: string) => fam(slug, '/campaigns'),
            show: (slug: string, campaignId: Param) => fam(slug, `/campaigns/${campaignId}`),
            update: (slug: string, campaignId: Param) => fam(slug, `/campaigns/${campaignId}`),
            activate: (slug: string, campaignId: Param) => fam(slug, `/campaigns/${campaignId}/activate`),
            close: (slug: string, campaignId: Param) => fam(slug, `/campaigns/${campaignId}/close`),
            cancel: (slug: string, campaignId: Param) => fam(slug, `/campaigns/${campaignId}/cancel`),
            obligationPaymentStore: (slug: string, obligationId: Param) =>
                fam(slug, `/campaigns/obligations/${obligationId}/payments`),
            obligationWaiverStore: (slug: string, obligationId: Param) =>
                fam(slug, `/campaigns/obligations/${obligationId}/waivers`),
        },

        settings: {
            edit: (slug: string) => fam(slug, '/family/settings'),
            update: (slug: string) => fam(slug, '/family/settings'),
            reminderSettingsUpdate: (slug: string) => fam(slug, '/family/reminder-settings'),
            categoriesStore: (slug: string) => fam(slug, '/family/categories'),
            categoriesUpdate: (slug: string, categoryId: Param) => fam(slug, `/family/categories/${categoryId}`),
            categoriesDestroy: (slug: string, categoryId: Param) => fam(slug, `/family/categories/${categoryId}`),
            banks: (slug: string) => fam(slug, '/family/banks'),
            archiveShow: (slug: string) => fam(slug, '/family/archive'),
            archiveStore: (slug: string) => fam(slug, '/family/archive'),
            archiveRestore: (slug: string) => fam(slug, '/family/archive/restore'),
            archiveExport: (slug: string) => fam(slug, '/family/archive/export'),
            invitations: (slug: string) => fam(slug, '/family/invitations'),
            invitationsStore: (slug: string) => fam(slug, '/family/invitations'),
            invitationsDestroy: (slug: string, invitationId: Param) => fam(slug, `/family/invitations/${invitationId}`),
        },
    },
} as const;
