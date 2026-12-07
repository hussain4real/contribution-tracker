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

    public const FamilyMemberLimit = 25;

    public const GrowthMemberLimit = 75;

    public const OrganizationMemberLimit = 250;

    public const FreeFeatures = [self::BasicContributions, self::ManualPayments];

    public const AllPaidFeatures = [
        ...self::FreeFeatures,
        self::OnlinePayments,
        self::EmailReminders,
        self::WebPushReminders,
        self::WhatsappReminders,
        self::WhatsappMessaging,
        self::Reports,
        self::Exports,
        self::Reconciliation,
        self::Campaigns,
        self::PaymentProofs,
        self::Disputes,
        self::Autopay,
        self::ExpenseApprovals,
        self::AiAssistant,
        self::PrioritySupport,
        self::Branches,
        self::CustomRoles,
    ];

    public const FamilyFeatures = self::AllPaidFeatures;

    public const GrowthFeatures = self::AllPaidFeatures;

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

    public static function monthlyAiRequestLimit(string $slug): ?int
    {
        return match ($slug) {
            self::Free => 0,
            self::Family => 100,
            self::Growth => 300,
            self::Organization => 1000,
            default => null,
        };
    }

    public static function monthlyWhatsAppMessageLimit(string $slug): ?int
    {
        return match ($slug) {
            self::Free => 0,
            self::Family => 100,
            self::Growth => 300,
            self::Organization => 1000,
            default => null,
        };
    }

    /**
     * @return array<string, array{audience: string, summary: string, is_recommended: bool}>
     */
    public static function subscriptionCardMetadata(): array
    {
        return [
            self::Free => [
                'audience' => 'Small groups testing a shared ledger',
                'summary' => 'Track obligations, categories, manual payments, and member balances for up to 5 members.',
                'is_recommended' => false,
            ],
            self::Family => [
                'audience' => 'Active family funds (free for 6 months for every new family)',
                'summary' => 'Includes every feature for up to 25 members, plus 100 AI requests and 100 WhatsApp messages per month.',
                'is_recommended' => true,
            ],
            self::Growth => [
                'audience' => 'Extended families and growing groups',
                'summary' => 'Includes every feature for up to 75 members, plus 300 AI requests and 300 WhatsApp messages per month.',
                'is_recommended' => false,
            ],
            self::Organization => [
                'audience' => 'Associations, NGOs, churches, and alumni groups',
                'summary' => 'Includes every feature for up to 250 members, plus 1,000 AI requests and 1,000 WhatsApp messages per month.',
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
     *     monthly_ai_requests: int|null,
     *     monthly_whatsapp_messages: int|null,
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
            'monthly_ai_requests' => self::monthlyAiRequestLimit($plan->slug),
            'monthly_whatsapp_messages' => self::monthlyWhatsAppMessageLimit($plan->slug),
            'features' => $plan->features ?? [],
            'is_current' => $currentPlan?->id === $plan->id,
            ...$metadata,
        ];
    }
}
