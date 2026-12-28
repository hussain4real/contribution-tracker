import { Form, Link } from '@inertiajs/react';
import { AlertTriangle, MessageSquare, Plus } from 'lucide-react';
import { useState } from 'react';
import { InputError } from '@/components/InputError';
import {
    Badge,
    Button,
    Card,
    CardContent,
    Dialog,
    EmptyState,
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
import { formatDate } from '@/lib/utils';

type DisputeStatusValue = 'open' | 'responded' | 'resolved' | 'rejected' | (string & {});

interface DisputeRow {
    id: number;
    subject: string;
    disputable_type: string;
    disputable_id: number;
    status: DisputeStatusValue;
    status_label: string;
    opened_by_name: string;
    messages_count: number;
    created_at: string;
}

interface OptionItem {
    id: number;
    label: string;
}

interface DisputesIndexProps {
    disputes: DisputeRow[];
    can_manage: boolean;
    disputable_options: {
        contribution: OptionItem[];
        payment_batch: OptionItem[];
        campaign_obligation: OptionItem[];
    };
}

function disputeVariant(status: DisputeStatusValue): 'warning' | 'info' | 'success' | 'destructive' | 'secondary' {
    switch (status) {
        case 'open':
            return 'warning';
        case 'responded':
            return 'info';
        case 'resolved':
            return 'success';
        case 'rejected':
            return 'destructive';
        default:
            return 'secondary';
    }
}

export default function DisputesIndex({ disputes, can_manage, disputable_options }: DisputesIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [openModal, setOpenModal] = useState(false);
    const [disputableType, setDisputableType] = useState<'contribution' | 'payment_batch' | 'campaign_obligation'>(
        'contribution',
    );

    const optionsForType = disputable_options[disputableType] ?? [];

    return (
        <AppLayout title="Disputes">
            <PageHeader
                title="Payment Disputes"
                description={
                    can_manage
                        ? 'Review member billing questions and resolve discrepancies transparently.'
                        : 'Raise a question about a contribution, receipt, or campaign obligation.'
                }
                actions={
                    <Button
                        leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                        onClick={() => setOpenModal(true)}
                    >
                        Open dispute
                    </Button>
                }
            />

            {disputes.length === 0 ? (
                <EmptyState
                    icon={<AlertTriangle className="h-5 w-5" />}
                    title="No disputes logged"
                    description="Everything looks reconciled. If you ever spot a discrepancy, open a dispute here."
                    action={
                        <Button variant="outline" onClick={() => setOpenModal(true)}>
                            Open a dispute
                        </Button>
                    }
                />
            ) : (
                <Card className="overflow-hidden">
                    <CardContent className="p-0">
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Subject</TableHead>
                                    <TableHead>Item</TableHead>
                                    <TableHead>Opened By</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead>Replies</TableHead>
                                    <TableHead>Date</TableHead>
                                    <TableHead className="text-right">Action</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {disputes.map((d) => (
                                    <TableRow key={d.id}>
                                        <TableCell className="font-medium">
                                            <Link
                                                href={routes.family.disputes.show(slug, d.id)}
                                                className="hover:text-primary hover:underline"
                                            >
                                                {d.subject}
                                            </Link>
                                        </TableCell>
                                        <TableCell className="text-xs text-muted-foreground capitalize">
                                            {d.disputable_type.replaceAll('_', ' ')} #{d.disputable_id}
                                        </TableCell>
                                        <TableCell className="text-sm">{d.opened_by_name}</TableCell>
                                        <TableCell>
                                            <Badge variant={disputeVariant(d.status)}>{d.status_label}</Badge>
                                        </TableCell>
                                        <TableCell className="text-sm text-muted-foreground tabular-money">
                                            <span className="inline-flex items-center gap-1">
                                                <MessageSquare className="h-3.5 w-3.5" aria-hidden="true" />
                                                {d.messages_count}
                                            </span>
                                        </TableCell>
                                        <TableCell className="text-sm text-muted-foreground">
                                            {formatDate(d.created_at)}
                                        </TableCell>
                                        <TableCell className="text-right">
                                            <Link
                                                href={routes.family.disputes.show(slug, d.id)}
                                                className="text-xs font-medium text-primary hover:underline"
                                            >
                                                Open
                                            </Link>
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    </CardContent>
                </Card>
            )}

            <Dialog
                open={openModal}
                onClose={() => setOpenModal(false)}
                title="Open a Payment Dispute"
                description="Choose the record in question and explain what looks incorrect."
                size="md"
            >
                <Form action={routes.family.disputes.store(slug)} method="post" onSuccess={() => setOpenModal(false)}>
                    {({ errors, processing }) => (
                        <div className="space-y-4">
                            <div className="space-y-1.5">
                                <Label htmlFor="dispute-type" required>
                                    Record type
                                </Label>
                                <Select
                                    id="dispute-type"
                                    name="disputable_type"
                                    value={disputableType}
                                    onChange={(e) =>
                                        setDisputableType(
                                            e.target.value as 'contribution' | 'payment_batch' | 'campaign_obligation',
                                        )
                                    }
                                >
                                    <option value="contribution">Monthly contribution</option>
                                    <option value="payment_batch">Payment receipt</option>
                                    <option value="campaign_obligation">Campaign obligation</option>
                                </Select>
                                <InputError message={errors.disputable_type} />
                            </div>

                            <div className="space-y-1.5">
                                <Label htmlFor="dispute-item" required>
                                    Select record
                                </Label>
                                <Select
                                    id="dispute-item"
                                    name="disputable_id"
                                    required
                                    defaultValue={optionsForType[0] ? String(optionsForType[0].id) : ''}
                                    key={disputableType}
                                >
                                    {optionsForType.length === 0 ? (
                                        <option value="" disabled>
                                            No records available for this type
                                        </option>
                                    ) : (
                                        optionsForType.map((opt) => (
                                            <option key={opt.id} value={String(opt.id)}>
                                                {opt.label}
                                            </option>
                                        ))
                                    )}
                                </Select>
                                <InputError message={errors.disputable_id} />
                            </div>

                            <div className="space-y-1.5">
                                <Label htmlFor="dispute-subject" required>
                                    Subject
                                </Label>
                                <Input
                                    id="dispute-subject"
                                    name="subject"
                                    type="text"
                                    required
                                    minLength={3}
                                    placeholder="e.g. Transfer on 12th not reflected"
                                    invalid={Boolean(errors.subject)}
                                />
                                <InputError message={errors.subject} />
                            </div>

                            <div className="space-y-1.5">
                                <Label htmlFor="dispute-desc" required>
                                    Description
                                </Label>
                                <Textarea
                                    id="dispute-desc"
                                    name="description"
                                    required
                                    minLength={5}
                                    rows={4}
                                    placeholder="Share the date, amount, or transfer reference to help officers investigate."
                                    invalid={Boolean(errors.description)}
                                />
                                <InputError message={errors.description} />
                            </div>

                            <div className="flex justify-end gap-2 pt-2">
                                <Button variant="outline" onClick={() => setOpenModal(false)}>
                                    Cancel
                                </Button>
                                <Button type="submit" loading={processing} disabled={optionsForType.length === 0}>
                                    Submit dispute
                                </Button>
                            </div>
                        </div>
                    )}
                </Form>
            </Dialog>
        </AppLayout>
    );
}
