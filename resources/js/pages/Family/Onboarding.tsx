import { Link, router } from '@inertiajs/react';
import { ArrowRight, CheckCircle2, Circle } from 'lucide-react';
import { useState } from 'react';
import {
    Badge,
    Button,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    PageHeader,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface OnboardingStep {
    key: string;
    title: string;
    description: string;
    completed: boolean;
    optional: boolean;
    url: string;
}

interface OnboardingProps {
    guide: {
        completed: number;
        total: number;
        next: { title: string; url: string } | null;
        steps: OnboardingStep[];
        invitations: { pending: number; expired: number; accepted: number };
        rules: Array<{ name: string; monthly_amount: number }>;
    };
}

function normalizeStepUrl(step: OnboardingStep, slug: string): string {
    if (step.key === 'workspace' || step.key === 'bank') {
        return routes.family.settings.edit(slug);
    }
    if (step.key === 'rules') {
        return `${routes.family.settings.edit(slug)}#contribution-categories`;
    }
    if (step.key === 'reminders') {
        return `${routes.family.settings.edit(slug)}#reminder-settings`;
    }
    if (step.key === 'invitations' || step.key === 'members') {
        return `${routes.family.settings.invitations(slug)}?invite=1`;
    }
    if (step.key === 'payment' || step.key === 'payments') {
        return routes.family.payments.index(slug);
    }
    if (step.url.startsWith('/f/')) {
        return step.url;
    }
    if (step.url.includes('/settings')) return routes.family.settings.edit(slug);
    if (step.url.includes('/invitations')) return routes.family.settings.invitations(slug);
    if (step.url.includes('/payments')) return routes.family.payments.index(slug);
    return routes.family.dashboard(slug);
}

export default function FamilyOnboarding({ guide }: OnboardingProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';
    const [reviewing, setReviewing] = useState<string | null>(null);

    const markReviewed = (step: 'workspace' | 'rules') => {
        setReviewing(step);
        router.patch(
            routes.family.onboardingReview(slug),
            { step },
            {
                preserveScroll: true,
                onFinish: () => setReviewing(null),
            },
        );
    };

    const pct = guide.total > 0 ? Math.round((guide.completed / guide.total) * 100) : 100;

    return (
        <AppLayout title="Get Started">
            <PageHeader
                title="Family Setup Checklist"
                description="Complete these steps so members can receive reminders, pay dues, and trust every balance."
                badge={
                    <Badge variant={pct === 100 ? 'success' : 'info'}>
                        {guide.completed} / {guide.total} complete
                    </Badge>
                }
            />

            <div className="max-w-3xl space-y-6">
                <Card>
                    <CardContent className="space-y-3 p-5">
                        <div className="flex items-center justify-between text-sm">
                            <span className="font-medium text-foreground">Workspace readiness</span>
                            <span className="font-semibold text-primary tabular-money">{pct}%</span>
                        </div>
                        <div className="h-2.5 w-full overflow-hidden rounded-full bg-muted">
                            <div
                                className="h-full rounded-full bg-primary transition-[width] duration-300"
                                style={{ width: `${pct}%` }}
                            />
                        </div>
                    </CardContent>
                </Card>

                <div className="space-y-3">
                    {guide.steps.map((step) => {
                        const targetUrl = normalizeStepUrl(step, slug);
                        const reviewable = step.key === 'workspace' || step.key === 'rules';
                        return (
                            <Card
                                key={step.key}
                                className={
                                    step.completed ? 'border-emerald-200/70 dark:border-emerald-900/50' : undefined
                                }
                            >
                                <CardContent className="flex flex-col justify-between gap-4 p-5 sm:flex-row sm:items-center">
                                    <div className="flex items-start gap-3">
                                        {step.completed ? (
                                            <CheckCircle2
                                                className="mt-0.5 h-5 w-5 shrink-0 text-emerald-600 dark:text-emerald-400"
                                                aria-hidden="true"
                                            />
                                        ) : (
                                            <Circle
                                                className="mt-0.5 h-5 w-5 shrink-0 text-muted-foreground"
                                                aria-hidden="true"
                                            />
                                        )}
                                        <div className="space-y-1">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <h2 className="text-sm font-semibold text-foreground">{step.title}</h2>
                                                {step.optional && <Badge variant="secondary">Optional</Badge>}
                                                {step.completed && <Badge variant="success">Done</Badge>}
                                            </div>
                                            <p className="text-sm text-muted-foreground">{step.description}</p>
                                        </div>
                                    </div>

                                    <div className="flex shrink-0 flex-wrap items-center gap-2 pl-8 sm:pl-0">
                                        {reviewable && !step.completed && (
                                            <Button
                                                variant="outline"
                                                size="sm"
                                                loading={reviewing === step.key}
                                                onClick={() => markReviewed(step.key as 'workspace' | 'rules')}
                                            >
                                                Mark reviewed
                                            </Button>
                                        )}
                                        <Link
                                            href={targetUrl}
                                            className={buttonClasses({
                                                variant: step.completed ? 'ghost' : 'primary',
                                                size: 'sm',
                                            })}
                                        >
                                            <span>{step.completed ? 'Open' : 'Configure'}</span>
                                            <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                                        </Link>
                                    </div>
                                </CardContent>
                            </Card>
                        );
                    })}
                </div>

                {guide.rules.length > 0 && (
                    <Card>
                        <CardHeader>
                            <CardTitle>Current Contribution Rules</CardTitle>
                            <CardDescription>
                                Invitations sent: {guide.invitations.accepted} accepted · {guide.invitations.pending}{' '}
                                pending · {guide.invitations.expired} expired
                            </CardDescription>
                        </CardHeader>
                        <CardContent className="flex flex-wrap gap-2">
                            {guide.rules.map((rule) => (
                                <Badge key={rule.name} variant="secondary" className="py-1 text-xs">
                                    {rule.name}:{' '}
                                    <span className="ml-1 font-semibold tabular-money">
                                        {formatCurrency(rule.monthly_amount, currency)}/mo
                                    </span>
                                </Badge>
                            ))}
                        </CardContent>
                    </Card>
                )}
            </div>
        </AppLayout>
    );
}
