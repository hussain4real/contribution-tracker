<?php

declare(strict_types=1);

namespace App\Support;

use App\Models\PlatformPlan;

final class PlatformPlanCatalog
{
    public const Free = 'free';

    public const Family = 'family';

    public const Growth = 'growth';

    public const Organization = 'organization';

    public const BasicContributions = 'basic_contributions';

    public const ManualPayments = 'manual_payments';

    public const OnlinePayments = 'online_payments';

    public const EmailReminders = 'email_reminders';

    public const WebPushReminders = 'web_push_reminders';

    public const Reports = 'reports';

    public const Exports = 'exports';

    public const Reconciliation = 'reconciliation';

    public const Campaigns = 'campaigns';

    public const PaymentProofs = 'payment_proofs';

    public const Disputes = 'disputes';

    public const Autopay = 'autopay';

    public const ExpenseApprovals = 'expense_approvals';

    public const AiAssistant = 'ai_assistant';

    public const WhatsappReminders = 'whatsapp_reminders';

    public const WhatsappMessaging = 'whatsapp_messaging';

    public const PrioritySupport = 'priority_support';

    public const Branches = 'branches';

    public const CustomRoles = 'custom_roles';

    public const FreeMemberLimit = 5;

    public const GrowthMemberLimit = 75;

    public const FreeFeatures = [self::BasicContributions, self::ManualPayments];

    public const GrowthFeatures = [
        ...self::FreeFeatures,
        self::OnlinePayments,
        self::EmailReminders,
        self::WebPushReminders,
        self::WhatsappReminders,
        self::Reports,
        self::Exports,
        self::AiAssistant,
        self::Reconciliation,
        self::Campaigns,
        self::PaymentProofs,
        self::Disputes,
        self::Autopay,
    ];

    /**
     * @return array<string, string>
     */
    public static function featureLabels(): array
    {
        return [
            self::BasicContributions => 'Monthly Contributions',
            self::ManualPayments => 'Manual Payment Recording',
            self::OnlinePayments => 'Online Payments (Paystack)',
            self::EmailReminders => 'Email Reminders',
            self::WebPushReminders => 'Browser Push Reminders',
            self::Reports => 'Financial Reports',
            self::Exports => 'CSV Exports',
            self::Reconciliation => 'Bank Reconciliation',
            self::Campaigns => 'Campaigns & Special Contributions',
            self::PaymentProofs => 'Payment Proofs',
            self::Disputes => 'Member Disputes',
            self::Autopay => 'Paystack Autopay',
            self::ExpenseApprovals => 'Expense Approvals & Templates',
            self::AiAssistant => 'AI Agent & Report Summaries',
            self::WhatsappReminders => 'WhatsApp Reminders',
            self::WhatsappMessaging => 'WhatsApp Inbox & Replies',
            self::PrioritySupport => 'Priority Support',
            self::Branches => 'Branches & Multi-Site Scoping',
            self::CustomRoles => 'Custom Roles & Permissions',
        ];
    }

    /**
     * @return array<string, array{audience: string, summary: string, is_recommended: bool}>
     */
    public static function subscriptionCardMetadata(): array
    {
        return [
            self::Free => [
                'audience' => 'Tiny families testing the platform',
                'summary' => 'Track obligations, categories, manual payments, and member balances.',
                'is_recommended' => false,
            ],
            self::Family => [
                'audience' => 'Active family funds',
                'summary' => 'Add online self-pay, reports, and email, push, or WhatsApp reminders.',
                'is_recommended' => true,
            ],
            self::Growth => [
                'audience' => 'Large families and small groups',
                'summary' => 'Unlock CSV/PDF exports, bank reconciliation, WhatsApp reminders, and AI-assisted answers when the AI feature flag is active.',
                'is_recommended' => false,
            ],
            self::Organization => [
                'audience' => 'Associations, NGOs, churches, alumni groups, and workplace funds',
                'summary' => 'Add expense approval workflows, WhatsApp inbox workflows, priority support, and assisted onboarding.',
                'is_recommended' => false,
            ],
        ];
    }

    /**
     * @return array{
     *     id: int,
     *     name: string,
     *     slug: string,
     *     price: int,
     *     formatted_price: string,
     *     max_members: int|null,
     *     features: list<string>,
     *     is_current: bool,
     *     audience: string,
     *     summary: string,
     *     is_recommended: bool
     * }
     */
    public static function subscriptionCard(PlatformPlan $plan, ?PlatformPlan $currentPlan = null): array
    {
        $metadata = self::subscriptionCardMetadata()[$plan->slug] ?? null;

        if ($metadata === null) {
            $metadata = [
                'audience' => 'FamilyFunds workspace',
                'summary' => 'A custom package configured by the platform team.',
                'is_recommended' => false,
            ];
        }

        return [
            'id' => $plan->id,
            'name' => $plan->name,
            'slug' => $plan->slug,
            'price' => $plan->price,
            'formatted_price' => $plan->formattedPrice(),
            'max_members' => $plan->max_members,
            'features' => $plan->features ?? [],
            'is_current' => $currentPlan?->id === $plan->id,
            ...$metadata,
        ];
    }
}
