import { Link, router, useForm } from '@inertiajs/react';
import { BarChart3, Calendar, Clock, Download, Plus, Trash2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Checkbox,
    Dialog,
    DialogFooter,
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
    buttonClasses,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatDateTime } from '@/lib/utils';

interface OptionItem {
    value: string;
    label: string;
}

interface MemberOption {
    id: number;
    name: string;
}

interface ScheduleItem {
    id: number;
    name: string;
    report_type: string;
    format: string;
    frequency: string;
    next_run_at: string;
    deliveries_count: number;
    is_active: boolean;
}

interface ReportsIndexProps {
    years: number[];
    current_year: number;
    current_month: number;
    selected_branch_id: number | null;
    report_types: OptionItem[];
    formats: OptionItem[];
    frequencies: OptionItem[];
    members: MemberOption[];
    schedules: ScheduleItem[];
    can_manage_schedules?: boolean;
}

const MONTHS = [
    { value: 1, label: 'January' },
    { value: 2, label: 'February' },
    { value: 3, label: 'March' },
    { value: 4, label: 'April' },
    { value: 5, label: 'May' },
    { value: 6, label: 'June' },
    { value: 7, label: 'July' },
    { value: 8, label: 'August' },
    { value: 9, label: 'September' },
    { value: 10, label: 'October' },
    { value: 11, label: 'November' },
    { value: 12, label: 'December' },
];

function defaultNextRunAt(): string {
    const d = new Date();
    d.setDate(d.getDate() + 1);
    const yyyy = d.getFullYear();
    const mm = String(d.getMonth() + 1).padStart(2, '0');
    const dd = String(d.getDate()).padStart(2, '0');
    return `${yyyy}-${mm}-${dd}T09:00`;
}

export default function ReportsIndex({
    years,
    current_year,
    current_month,
    selected_branch_id,
    report_types,
    formats,
    frequencies,
    members,
    schedules,
    can_manage_schedules = true,
}: ReportsIndexProps) {
    const { family, branches } = useAppProps();
    const slug = family?.slug ?? '';

    const [exportType, setExportType] = useState(report_types[0]?.value ?? 'contribution_register');
    const [exportFormat, setExportFormat] = useState(formats[0]?.value ?? 'csv');
    const [exportYear, setExportYear] = useState(String(current_year));
    const [exportMonth, setExportMonth] = useState(String(current_month));
    const [exportMemberId, setExportMemberId] = useState('');
    const [showSchedule, setShowSchedule] = useState(false);

    const scheduleForm = useForm({
        name: '',
        report_type: report_types[0]?.value ?? 'contribution_register',
        format: formats[0]?.value ?? 'pdf',
        frequency: frequencies[0]?.value ?? 'monthly',
        timezone: 'Africa/Lagos',
        next_run_at: defaultNextRunAt(),
        channels: ['email'] as string[],
        recipients_text: '',
        member_id: '',
        branch_id: selected_branch_id ? String(selected_branch_id) : '',
    });

    const toggleChannel = (channel: string) => {
        const next = scheduleForm.data.channels.includes(channel)
            ? scheduleForm.data.channels.filter((c) => c !== channel)
            : [...scheduleForm.data.channels, channel];
        scheduleForm.setData('channels', next);
    };

    const submitSchedule = (e: FormEvent) => {
        e.preventDefault();
        const recipients = scheduleForm.data.recipients_text
            .split(/[\n,;]+/)
            .map((s) => s.trim())
            .filter(Boolean);

        scheduleForm.transform((data) => {
            const filters: Record<string, unknown> = {};
            if (data.report_type === 'member_statement' && data.member_id) {
                filters.member_id = Number(data.member_id);
            }
            return {
                name: data.name,
                report_type: data.report_type,
                format: data.format,
                frequency: data.frequency,
                timezone: data.timezone,
                next_run_at: data.next_run_at,
                channels: data.channels,
                recipients,
                filters,
                branch_id: data.branch_id ? Number(data.branch_id) : null,
            };
        });
        scheduleForm.post(routes.family.reports.scheduleStore(slug), {
            preserveScroll: true,
            onSuccess: () => {
                setShowSchedule(false);
                scheduleForm.reset();
                scheduleForm.setData('next_run_at', defaultNextRunAt());
            },
        });
    };

    const exportUrl = routes.withQuery(routes.family.reports.export(slug), {
        type: exportType,
        format: exportFormat,
        year: exportYear,
        month: exportMonth || undefined,
        member_id: exportMemberId || undefined,
        branch_id: selected_branch_id ?? undefined,
    });

    return (
        <AppLayout title="Reports">
            <PageHeader
                title="Reports & exports"
                description="Review monthly and annual contribution summaries, download audit-ready exports, or automate recurring report delivery."
                actions={
                    can_manage_schedules && (
                        <Button
                            onClick={() => {
                                scheduleForm.clearErrors();
                                scheduleForm.setData('next_run_at', defaultNextRunAt());
                                setShowSchedule(true);
                            }}
                            leftIcon={<Plus className="h-4 w-4" aria-hidden="true" />}
                        >
                            New schedule
                        </Button>
                    )
                }
            />

            {family?.branches_enabled && branches && branches.length > 0 && (
                <div className="mb-6 flex max-w-xs items-center gap-2">
                    <Label htmlFor="report-branch-filter" className="shrink-0">
                        Branch
                    </Label>
                    <Select
                        id="report-branch-filter"
                        value={selected_branch_id ? String(selected_branch_id) : ''}
                        onChange={(e) =>
                            router.get(
                                routes.family.reports.index(slug),
                                e.target.value ? { branch_id: e.target.value } : {},
                                { preserveState: false },
                            )
                        }
                    >
                        <option value="">All accessible branches</option>
                        {branches.map((b) => (
                            <option key={b.id} value={b.id}>
                                {b.name}
                            </option>
                        ))}
                    </Select>
                </div>
            )}

            <div className="mb-6 grid gap-4 md:grid-cols-2">
                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <Calendar className="h-4 w-4 text-primary" aria-hidden="true" />
                            Monthly summary
                        </CardTitle>
                        <CardDescription>
                            Member-by-member expected, paid, and outstanding balances for a specific month.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Link
                            href={routes.withQuery(routes.family.reports.monthly(slug), {
                                year: current_year,
                                month: current_month,
                                branch_id: selected_branch_id ?? undefined,
                            })}
                            className={buttonClasses({ variant: 'outline' })}
                        >
                            Open monthly report
                        </Link>
                    </CardContent>
                </Card>

                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <BarChart3 className="h-4 w-4 text-primary" aria-hidden="true" />
                            Annual summary
                        </CardTitle>
                        <CardDescription>
                            Twelve-month collection trends and category totals across the entire year.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Link
                            href={routes.withQuery(routes.family.reports.annual(slug), {
                                year: current_year,
                                branch_id: selected_branch_id ?? undefined,
                            })}
                            className={buttonClasses({ variant: 'outline' })}
                        >
                            Open annual report
                        </Link>
                    </CardContent>
                </Card>
            </div>

            <Card className="mb-6">
                <CardHeader>
                    <CardTitle>Generate export</CardTitle>
                    <CardDescription>
                        Download a private CSV or PDF snapshot stored in your family archive.
                    </CardDescription>
                </CardHeader>
                <CardContent>
                    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                        <div className="space-y-1.5">
                            <Label htmlFor="exp-type">Report type</Label>
                            <Select id="exp-type" value={exportType} onChange={(e) => setExportType(e.target.value)}>
                                {report_types.map((t) => (
                                    <option key={t.value} value={t.value}>
                                        {t.label}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="exp-format">Format</Label>
                            <Select
                                id="exp-format"
                                value={exportFormat}
                                onChange={(e) => setExportFormat(e.target.value)}
                            >
                                {formats.map((f) => (
                                    <option key={f.value} value={f.value}>
                                        {f.label}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="exp-year">Year</Label>
                            <Select id="exp-year" value={exportYear} onChange={(e) => setExportYear(e.target.value)}>
                                {years.map((y) => (
                                    <option key={y} value={y}>
                                        {y}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="exp-month">Month</Label>
                            <Select id="exp-month" value={exportMonth} onChange={(e) => setExportMonth(e.target.value)}>
                                <option value="">Full year</option>
                                {MONTHS.map((m) => (
                                    <option key={m.value} value={m.value}>
                                        {m.label}
                                    </option>
                                ))}
                            </Select>
                        </div>

                        <div className="space-y-1.5">
                            <Label htmlFor="exp-member">Member (optional)</Label>
                            <Select
                                id="exp-member"
                                value={exportMemberId}
                                onChange={(e) => setExportMemberId(e.target.value)}
                            >
                                <option value="">All members</option>
                                {members.map((m) => (
                                    <option key={m.id} value={m.id}>
                                        {m.name}
                                    </option>
                                ))}
                            </Select>
                        </div>
                    </div>
                    <div className="mt-4 flex justify-end">
                        <a href={exportUrl} className={buttonClasses({ variant: 'primary' })}>
                            <Download className="h-4 w-4" aria-hidden="true" />
                            <span>Download report</span>
                        </a>
                    </div>
                </CardContent>
            </Card>

            <Card>
                <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                        <Clock className="h-4 w-4 text-muted-foreground" aria-hidden="true" />
                        Scheduled deliveries
                    </CardTitle>
                    <CardDescription>
                        Recurring report deliveries emailed or sent to officers automatically.
                    </CardDescription>
                </CardHeader>
                <CardContent className="p-0">
                    {schedules.length === 0 ? (
                        <div className="p-6">
                            <EmptyState
                                icon={<Clock className="h-5 w-5" aria-hidden="true" />}
                                title="No scheduled reports"
                                description="Schedule recurring monthly or quarterly financial statements for family officers."
                            />
                        </div>
                    ) : (
                        <Table>
                            <TableHeader>
                                <TableRow>
                                    <TableHead>Name</TableHead>
                                    <TableHead>Report</TableHead>
                                    <TableHead>Format</TableHead>
                                    <TableHead>Frequency</TableHead>
                                    <TableHead>Next run</TableHead>
                                    <TableHead className="text-right">Deliveries</TableHead>
                                    <TableHead>Status</TableHead>
                                    <TableHead className="text-right">Action</TableHead>
                                </TableRow>
                            </TableHeader>
                            <TableBody>
                                {schedules.map((s) => (
                                    <TableRow key={s.id}>
                                        <TableCell className="font-medium text-foreground">{s.name}</TableCell>
                                        <TableCell>{s.report_type}</TableCell>
                                        <TableCell>
                                            <Badge variant="outline">{s.format}</Badge>
                                        </TableCell>
                                        <TableCell>{s.frequency}</TableCell>
                                        <TableCell className="text-muted-foreground tabular-money">
                                            {formatDateTime(s.next_run_at)}
                                        </TableCell>
                                        <TableCell className="text-right tabular-money">{s.deliveries_count}</TableCell>
                                        <TableCell>
                                            <Badge variant={s.is_active ? 'success' : 'secondary'}>
                                                {s.is_active ? 'Active' : 'Paused'}
                                            </Badge>
                                        </TableCell>
                                        <TableCell className="text-right">
                                            {can_manage_schedules && (
                                                <Button
                                                    variant="ghost"
                                                    size="sm"
                                                    aria-label={`Delete ${s.name}`}
                                                    onClick={() =>
                                                        router.delete(
                                                            routes.family.reports.scheduleDestroy(slug, s.id),
                                                            {
                                                                preserveScroll: true,
                                                            },
                                                        )
                                                    }
                                                >
                                                    <Trash2 className="h-4 w-4 text-destructive" aria-hidden="true" />
                                                </Button>
                                            )}
                                        </TableCell>
                                    </TableRow>
                                ))}
                            </TableBody>
                        </Table>
                    )}
                </CardContent>
            </Card>

            <Dialog
                open={showSchedule}
                onClose={() => setShowSchedule(false)}
                title="Create report schedule"
                description="Automatically generate and deliver reports on your chosen cadence."
            >
                <form onSubmit={submitSchedule} className="space-y-4">
                    <div className="space-y-1.5">
                        <Label htmlFor="sched-name" required>
                            Schedule name
                        </Label>
                        <Input
                            id="sched-name"
                            value={scheduleForm.data.name}
                            onChange={(e) => scheduleForm.setData('name', e.target.value)}
                            placeholder="e.g. Monthly Trustee Summary"
                            required
                        />
                        <InputError message={scheduleForm.errors.name} />
                    </div>

                    <div className="grid gap-4 sm:grid-cols-3">
                        <div className="space-y-1.5">
                            <Label htmlFor="sched-type" required>
                                Report type
                            </Label>
                            <Select
                                id="sched-type"
                                value={scheduleForm.data.report_type}
                                onChange={(e) => scheduleForm.setData('report_type', e.target.value)}
                            >
                                {report_types.map((t) => (
                                    <option key={t.value} value={t.value}>
                                        {t.label}
                                    </option>
                                ))}
                            </Select>
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="sched-format" required>
                                Format
                            </Label>
                            <Select
                                id="sched-format"
                                value={scheduleForm.data.format}
                                onChange={(e) => scheduleForm.setData('format', e.target.value)}
                            >
                                {formats.map((f) => (
                                    <option key={f.value} value={f.value}>
                                        {f.label}
                                    </option>
                                ))}
                            </Select>
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="sched-freq" required>
                                Frequency
                            </Label>
                            <Select
                                id="sched-freq"
                                value={scheduleForm.data.frequency}
                                onChange={(e) => scheduleForm.setData('frequency', e.target.value)}
                            >
                                {frequencies.map((fq) => (
                                    <option key={fq.value} value={fq.value}>
                                        {fq.label}
                                    </option>
                                ))}
                            </Select>
                        </div>
                    </div>

                    {scheduleForm.data.report_type === 'member_statement' && (
                        <div className="space-y-1.5">
                            <Label htmlFor="sched-member" required>
                                Member
                            </Label>
                            <Select
                                id="sched-member"
                                value={scheduleForm.data.member_id}
                                onChange={(e) => scheduleForm.setData('member_id', e.target.value)}
                                required
                            >
                                <option value="">Select member...</option>
                                {members.map((m) => (
                                    <option key={m.id} value={String(m.id)}>
                                        {m.name}
                                    </option>
                                ))}
                            </Select>
                            <InputError message={scheduleForm.errors.member_id} />
                        </div>
                    )}

                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="sched-next" required>
                                First run
                            </Label>
                            <Input
                                id="sched-next"
                                type="datetime-local"
                                value={scheduleForm.data.next_run_at}
                                onChange={(e) => scheduleForm.setData('next_run_at', e.target.value)}
                                required
                            />
                            <InputError message={scheduleForm.errors.next_run_at} />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="sched-tz" required>
                                Timezone
                            </Label>
                            <Input
                                id="sched-tz"
                                value={scheduleForm.data.timezone}
                                onChange={(e) => scheduleForm.setData('timezone', e.target.value)}
                                required
                            />
                            <InputError message={scheduleForm.errors.timezone} />
                        </div>
                    </div>

                    <div className="space-y-1.5">
                        <Label required>Delivery channels</Label>
                        <div className="flex items-center gap-5 pt-1">
                            <Checkbox
                                id="ch-email"
                                label="Email"
                                checked={scheduleForm.data.channels.includes('email')}
                                onChange={() => toggleChannel('email')}
                            />
                            <Checkbox
                                id="ch-whatsapp"
                                label="WhatsApp"
                                checked={scheduleForm.data.channels.includes('whatsapp')}
                                onChange={() => toggleChannel('whatsapp')}
                            />
                        </div>
                        <InputError message={scheduleForm.errors.channels} />
                    </div>

                    <div className="space-y-1.5">
                        <Label htmlFor="sched-recipients" required>
                            Recipients (emails or phone numbers, comma or newline separated)
                        </Label>
                        <Input
                            id="sched-recipients"
                            value={scheduleForm.data.recipients_text}
                            onChange={(e) => scheduleForm.setData('recipients_text', e.target.value)}
                            placeholder="treasurer@example.com, +2348012345678"
                            required
                        />
                        <InputError
                            message={
                                scheduleForm.errors.recipients_text ??
                                (scheduleForm.errors as Record<string, string | undefined>).recipients
                            }
                        />
                    </div>

                    <DialogFooter>
                        <Button variant="outline" onClick={() => setShowSchedule(false)}>
                            Cancel
                        </Button>
                        <Button type="submit" loading={scheduleForm.processing}>
                            Create schedule
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </AppLayout>
    );
}
