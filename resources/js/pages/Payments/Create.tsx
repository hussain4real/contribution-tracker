import { router, usePage } from '@inertiajs/react';
import { CheckCircle2, Receipt, Sparkles } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardFooter,
    CardHeader,
    CardTitle,
    Input,
    Label,
    PageHeader,
    Select,
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
    Textarea,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

interface PendingContribution {
    id: number;
    year: number;
    month: number;
    expected_amount: number;
    total_paid: number;
    balance: number;
    status: string;
    period_label: string;
}

interface AllocationLine {
    year: number;
    month: number;
    period: string;
    amount: number;
}

interface ReviewResponse {
    allocations: AllocationLine[];
    outstanding: number;
    advance: number;
    possible_duplicate: boolean;
    token: string;
}

interface PaymentsCreateProps {
    member: {
        id: number;
        name: string;
        email: string;
        category: string | null;
        category_label: string | null;
    };
    pending_contributions: PendingContribution[];
    category_amount: number;
    formatted_amount: string;
    paymentMethods: Array<{ value: string; label: string }>;
    aiDraft?: Record<string, unknown> | null;
    idempotencyKey: string;
}

function readXsrfToken(): string {
    if (typeof document === 'undefined') return '';
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : '';
}

function draftStr(draft: Record<string, unknown> | null | undefined, key: string): string {
    const val = draft?.[key];
    if (typeof val === 'string') return val;
    if (typeof val === 'number' || typeof val === 'boolean') return String(val);
    return '';
}

export default function PaymentsCreate({
    member,
    pending_contributions,
    category_amount,
    paymentMethods,
    aiDraft,
    idempotencyKey,
}: PaymentsCreateProps) {
    const { family } = useAppProps();
    const { errors } = usePage<{ errors: Record<string, string> }>().props;
    const slug = family?.slug ?? '';
    const currency = family?.currency ?? 'NGN';

    const today = new Date().toISOString().slice(0, 10);
    const totalPending = pending_contributions.reduce((acc, c) => acc + c.balance, 0);

    const [amount, setAmount] = useState(
        draftStr(aiDraft, 'amount') || String(totalPending > 0 ? totalPending : category_amount || ''),
    );
    const [paidAt, setPaidAt] = useState(draftStr(aiDraft, 'paid_at') || today);
    const [method, setMethod] = useState(draftStr(aiDraft, 'method') || paymentMethods[0]?.value || 'cash');
    const [reference, setReference] = useState(draftStr(aiDraft, 'reference'));
    const [notes, setNotes] = useState(draftStr(aiDraft, 'notes'));
    const [targetYear, setTargetYear] = useState(draftStr(aiDraft, 'target_year'));
    const [targetMonth, setTargetMonth] = useState(draftStr(aiDraft, 'target_month'));

    const [review, setReview] = useState<ReviewResponse | null>(null);
    const [reviewing, setReviewing] = useState(false);
    const [reviewError, setReviewError] = useState<string | null>(null);
    const [submitting, setSubmitting] = useState(false);

    const clearReview = () => {
        if (review) setReview(null);
        if (reviewError) setReviewError(null);
    };

    const payload = () => ({
        member_id: member.id,
        amount: Number(amount),
        paid_at: paidAt,
        method,
        reference: reference.trim() || null,
        notes: notes.trim() || null,
        idempotency_key: idempotencyKey,
        target_year: targetYear ? Number(targetYear) : null,
        target_month: targetMonth ? Number(targetMonth) : null,
    });

    const handleReview = async (event: FormEvent) => {
        event.preventDefault();
        setReviewError(null);
        setReviewing(true);
        try {
            const response = await fetch(routes.family.payments.review(slug), {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'application/json',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: JSON.stringify(payload()),
            });
            const data = (await response.json()) as ReviewResponse & {
                message?: string;
                errors?: Record<string, string[] | string>;
            };
            if (!response.ok) {
                const firstErr = data.errors ? Object.values(data.errors)[0] : null;
                const msg = Array.isArray(firstErr) ? firstErr[0] : firstErr;
                setReviewError(msg || data.message || 'Unable to preview payment allocation.');
                return;
            }
            setReview(data);
        } catch {
            setReviewError('Could not reach the server to preview this payment.');
        } finally {
            setReviewing(false);
        }
    };

    const handleConfirmRecord = () => {
        if (!review) return;
        setSubmitting(true);
        router.post(
            routes.family.payments.store(slug),
            {
                ...payload(),
                review_token: review.token,
            },
            {
                onFinish: () => setSubmitting(false),
            },
        );
    };

    return (
        <AppLayout title={`Record Payment — ${member.name}`}>
            <PageHeader
                title={`Record payment for ${member.name}`}
                description={`${member.category_label ?? 'Member'} · Standard monthly dues: ${formatCurrency(category_amount, currency)}`}
                backHref={routes.family.payments.index(slug)}
                backLabel="Back to payments"
            />

            <div className="grid gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    {aiDraft && (
                        <Alert
                            variant="info"
                            title={
                                <span className="inline-flex items-center gap-1.5">
                                    <Sparkles className="h-4 w-4" aria-hidden="true" />
                                    AI draft payment prefilled
                                </span>
                            }
                        >
                            Please review every amount, date, and reference carefully before confirming.
                        </Alert>
                    )}

                    {(errors.payment || errors.review || reviewError) && (
                        <Alert variant="destructive">{errors.payment || errors.review || reviewError}</Alert>
                    )}

                    <Card>
                        <CardHeader>
                            <CardTitle>Payment Details</CardTitle>
                            <CardDescription>
                                Step 1: Enter payment details and preview how the funds will be allocated across months.
                            </CardDescription>
                        </CardHeader>

                        <form onSubmit={handleReview}>
                            <CardContent className="space-y-5">
                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div className="space-y-1.5">
                                        <Label htmlFor="amount" required>
                                            Amount ({currency})
                                        </Label>
                                        <Input
                                            id="amount"
                                            type="number"
                                            min={1}
                                            required
                                            value={amount}
                                            onChange={(e) => {
                                                setAmount(e.target.value);
                                                clearReview();
                                            }}
                                            invalid={Boolean(errors.amount)}
                                        />
                                        <InputError message={errors.amount} />
                                    </div>

                                    <div className="space-y-1.5">
                                        <Label htmlFor="paid_at" required>
                                            Date paid
                                        </Label>
                                        <Input
                                            id="paid_at"
                                            type="date"
                                            required
                                            value={paidAt}
                                            onChange={(e) => {
                                                setPaidAt(e.target.value);
                                                clearReview();
                                            }}
                                            invalid={Boolean(errors.paid_at)}
                                        />
                                        <InputError message={errors.paid_at} />
                                    </div>
                                </div>

                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div className="space-y-1.5">
                                        <Label htmlFor="method" required>
                                            Payment method
                                        </Label>
                                        <Select
                                            id="method"
                                            value={method}
                                            onChange={(e) => {
                                                setMethod(e.target.value);
                                                clearReview();
                                            }}
                                            invalid={Boolean(errors.method)}
                                        >
                                            {paymentMethods.map((m) => (
                                                <option key={m.value} value={m.value}>
                                                    {m.label}
                                                </option>
                                            ))}
                                        </Select>
                                        <InputError message={errors.method} />
                                    </div>

                                    <div className="space-y-1.5">
                                        <Label htmlFor="reference">Reference (optional)</Label>
                                        <Input
                                            id="reference"
                                            type="text"
                                            value={reference}
                                            onChange={(e) => {
                                                setReference(e.target.value);
                                                clearReview();
                                            }}
                                            placeholder="Bank transfer ref or slip #"
                                            invalid={Boolean(errors.reference)}
                                        />
                                        <InputError message={errors.reference} />
                                    </div>
                                </div>

                                <div className="grid gap-4 sm:grid-cols-2">
                                    <div className="space-y-1.5">
                                        <Label htmlFor="target_year">Target year (optional advance)</Label>
                                        <Input
                                            id="target_year"
                                            type="number"
                                            min={2020}
                                            max={2100}
                                            placeholder="Auto oldest unpaid"
                                            value={targetYear}
                                            onChange={(e) => {
                                                setTargetYear(e.target.value);
                                                clearReview();
                                            }}
                                            invalid={Boolean(errors.target_year)}
                                        />
                                        <InputError message={errors.target_year} />
                                    </div>

                                    <div className="space-y-1.5">
                                        <Label htmlFor="target_month">Target month (optional)</Label>
                                        <Select
                                            id="target_month"
                                            value={targetMonth}
                                            onChange={(e) => {
                                                setTargetMonth(e.target.value);
                                                clearReview();
                                            }}
                                            invalid={Boolean(errors.target_month)}
                                        >
                                            <option value="">Auto oldest unpaid</option>
                                            {Array.from({ length: 12 }, (_, idx) => (
                                                <option key={idx + 1} value={String(idx + 1)}>
                                                    {new Intl.DateTimeFormat('en-GB', { month: 'long' }).format(
                                                        new Date(Date.UTC(2026, idx, 1)),
                                                    )}
                                                </option>
                                            ))}
                                        </Select>
                                        <InputError message={errors.target_month} />
                                    </div>
                                </div>

                                <div className="space-y-1.5">
                                    <Label htmlFor="notes">Notes (optional)</Label>
                                    <Textarea
                                        id="notes"
                                        value={notes}
                                        onChange={(e) => {
                                            setNotes(e.target.value);
                                            clearReview();
                                        }}
                                        placeholder="Any helpful context for the receipt or audit log"
                                        invalid={Boolean(errors.notes)}
                                    />
                                    <InputError message={errors.notes} />
                                </div>
                            </CardContent>

                            <CardFooter className="justify-end">
                                <Button type="submit" variant={review ? 'outline' : 'primary'} loading={reviewing}>
                                    <Receipt className="h-4 w-4" aria-hidden="true" />
                                    {review ? 'Refresh preview' : 'Preview allocation'}
                                </Button>
                            </CardFooter>
                        </form>
                    </Card>

                    {review && (
                        <Card className="border-primary/35">
                            <CardHeader>
                                <CardTitle className="flex items-center gap-2">
                                    <CheckCircle2 className="h-5 w-5 text-primary" aria-hidden="true" />
                                    Step 2: Confirm Allocation
                                </CardTitle>
                                <CardDescription>
                                    Verify how {formatCurrency(Number(amount), currency)} will be applied before issuing
                                    the receipt.
                                </CardDescription>
                            </CardHeader>
                            <CardContent className="space-y-4">
                                {review.possible_duplicate && (
                                    <Alert variant="warning" title="Possible duplicate reference">
                                        Another receipt in this family already uses this reference number. Confirm only
                                        if this is a separate payment.
                                    </Alert>
                                )}

                                <Table>
                                    <TableHeader>
                                        <TableRow>
                                            <TableHead>Period</TableHead>
                                            <TableHead className="text-right">Allocated Amount</TableHead>
                                        </TableRow>
                                    </TableHeader>
                                    <TableBody>
                                        {review.allocations.map((line) => (
                                            <TableRow key={`${line.year}-${line.month}`}>
                                                <TableCell className="font-medium">{line.period}</TableCell>
                                                <TableCell className="text-right font-semibold tabular-money">
                                                    {formatCurrency(line.amount, currency)}
                                                </TableCell>
                                            </TableRow>
                                        ))}
                                    </TableBody>
                                </Table>

                                <div className="flex flex-wrap gap-6 rounded-md bg-muted/40 p-3 text-sm">
                                    <div>
                                        <span className="text-muted-foreground">Applied to outstanding: </span>
                                        <strong className="tabular-money">
                                            {formatCurrency(review.outstanding, currency)}
                                        </strong>
                                    </div>
                                    <div>
                                        <span className="text-muted-foreground">Applied as advance: </span>
                                        <strong className="tabular-money">
                                            {formatCurrency(review.advance, currency)}
                                        </strong>
                                    </div>
                                </div>
                            </CardContent>
                            <CardFooter className="justify-end">
                                <Button variant="outline" onClick={() => setReview(null)}>
                                    Edit details
                                </Button>
                                <Button loading={submitting} onClick={handleConfirmRecord}>
                                    Confirm &amp; issue receipt
                                </Button>
                            </CardFooter>
                        </Card>
                    )}
                </div>

                <Card className="h-fit">
                    <CardHeader>
                        <CardTitle>Pending Balances</CardTitle>
                        <CardDescription>
                            Total due:{' '}
                            <strong className="tabular-money">{formatCurrency(totalPending, currency)}</strong>
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        {pending_contributions.length === 0 ? (
                            <p className="text-sm text-muted-foreground">
                                No unpaid balances. Any payment recorded will be applied in advance.
                            </p>
                        ) : (
                            <ul className="divide-y divide-border/70">
                                {pending_contributions.map((c) => (
                                    <li
                                        key={c.id}
                                        className="flex items-center justify-between gap-2 py-2.5 first:pt-0 last:pb-0"
                                    >
                                        <div>
                                            <p className="text-sm font-medium text-foreground">{c.period_label}</p>
                                            <Badge
                                                variant={
                                                    c.status === 'overdue'
                                                        ? 'destructive'
                                                        : c.status === 'partial'
                                                          ? 'warning'
                                                          : 'secondary'
                                                }
                                            >
                                                {c.status}
                                            </Badge>
                                        </div>
                                        <span className="text-sm font-semibold tabular-money">
                                            {formatCurrency(c.balance, currency)}
                                        </span>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </CardContent>
                </Card>
            </div>
        </AppLayout>
    );
}
