import { useForm } from '@inertiajs/react';
import { ContactRound, FileUser, Mail, MessageCircle, Plus, Send, X } from 'lucide-react';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Alert, Button, Dialog, Input, Label, Select } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import {
    checkSelectionSize,
    getContactPicker,
    invitationCountries,
    isLocalPhone,
    maxInvitationContacts,
    phoneForInvitation,
    readContactCards,
    reviewDestinations,
    type InvitationContact,
    type InvitationDestination,
} from '@/lib/invitationContacts';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

export interface InvitationOptions {
    defaultCountry: string;
    roles: Array<{ value: string; label: string }>;
    categories: Array<{ id: number; name: string; monthly_amount: number }>;
}

interface InvitationDialogProps extends InvitationOptions {
    initialContacts?: InvitationDestination[];
    onClose: () => void;
}

type Row = InvitationDestination & InvitationContact & { country: string; missing: boolean };
const channels = { email: 'Email', whatsapp: 'WhatsApp' };
const countries = invitationCountries();

function contactRow(country: string, contact?: InvitationContact): Row {
    const { name, choices } = contact ?? { name: '', choices: [] };
    const selected = choices.length === 1 ? choices[0] : null;
    return {
        method: selected?.method ?? 'email',
        value: selected?.value ?? '',
        country,
        name,
        choices,
        missing: Boolean(contact && !choices.length),
    };
}

function ContactLabel({ name, index }: { name: string; index: number }) {
    return (
        <span className="min-w-0 text-sm font-semibold [overflow-wrap:anywhere]">
            {name ? (
                <>
                    {index + 1}. <bdi>{name}</bdi>
                </>
            ) : (
                <>Contact {index + 1}</>
            )}
        </span>
    );
}

function ContactRow({
    row,
    index,
    error,
    change,
    remove,
}: {
    row: Row;
    index: number;
    error?: string;
    change: (patch: Partial<Row>) => void;
    remove?: () => void;
}) {
    const id = `inv-contact-${index}`;
    const phone = row.method === 'whatsapp';
    const local = phone && isLocalPhone(row.value);
    const number = local && phoneForInvitation(row.value, row.country);
    const choose = row.choices.length > 1 && !row.value;
    return (
        <div className={remove ? 'space-y-3 rounded-lg border border-border p-3' : 'space-y-3'}>
            {remove && (
                <div className="flex items-center justify-between gap-2">
                    <ContactLabel name={row.name} index={index} />
                    <Button
                        size="sm"
                        variant="ghost"
                        className="shrink-0 text-muted-foreground"
                        aria-label={`Remove contact ${index + 1}`}
                        onClick={remove}
                    >
                        <X aria-hidden="true" className="size-4" />
                        Remove
                    </Button>
                </div>
            )}
            {row.choices.length > 1 && (
                <div className="space-y-1.5">
                    <Label htmlFor={`${id}-choice`} required>
                        Choose one contact detail
                    </Label>
                    <Select
                        id={`${id}-choice`}
                        value={row.choices.findIndex((c) => c.value === row.value && c.method === row.method)}
                        onChange={(e) => change(row.choices[Number(e.target.value)])}
                    >
                        <option value="-1" disabled>
                            Select a number or email
                        </option>
                        {row.choices.map((d, i) => (
                            <option key={d.value} value={i}>
                                {channels[d.method]} · {d.value}
                            </option>
                        ))}
                    </Select>
                </div>
            )}
            {!choose && (
                <>
                    {row.missing && !row.value && (
                        <p className="text-sm text-muted-foreground">
                            No usable phone or email was shared. Enter one below or choose another contact.
                        </p>
                    )}
                    <div className="grid min-w-0 gap-3 sm:grid-cols-[8rem_minmax(0,1fr)]">
                        <div className="space-y-1.5">
                            <Label htmlFor={`${id}-method`} required>
                                Send by
                            </Label>
                            <Select
                                id={`${id}-method`}
                                value={row.method}
                                onChange={(event) =>
                                    change({
                                        method: event.target.value as Row['method'],
                                        value: '',
                                        name: '',
                                        choices: [],
                                    })
                                }
                            >
                                <option value="email">Email</option>
                                <option value="whatsapp">WhatsApp</option>
                            </Select>
                        </div>
                        <div className="min-w-0 space-y-1.5">
                            <Label htmlFor={id} required>
                                {phone ? 'WhatsApp number' : 'Email address'}
                            </Label>
                            <Input
                                id={id}
                                dir="ltr"
                                autoComplete="off"
                                type={phone ? 'tel' : 'email'}
                                value={row.value}
                                required
                                onChange={(event) => change({ value: event.target.value, name: '', choices: [] })}
                                placeholder={phone ? 'Local or international number' : 'member@example.com'}
                                invalid={Boolean(error)}
                                aria-describedby={error ? `${id}-error` : undefined}
                            />
                        </div>
                    </div>
                    {local && (
                        <div className="space-y-1.5">
                            <Label htmlFor={`${id}-country`}>Country for this number</Label>
                            <Select
                                id={`${id}-country`}
                                value={row.country}
                                onChange={(e) => change({ country: e.target.value })}
                            >
                                <option value="">Choose a country</option>
                                {countries.map((c) => (
                                    <option key={c.code} value={c.code}>
                                        {c.label}
                                    </option>
                                ))}
                            </Select>
                            <p className="text-xs text-muted-foreground" aria-live="polite">
                                {number ? (
                                    <>
                                        Will invite <bdi className="font-semibold text-foreground">{number}</bdi> on
                                        WhatsApp.
                                    </>
                                ) : (
                                    'Check the country and local number, or enter a number starting with +.'
                                )}
                            </p>
                        </div>
                    )}
                </>
            )}
            {error && (
                <div id={`${id}-error`} role="alert">
                    <InputError message={error} />
                </div>
            )}
        </div>
    );
}

export function InvitationDialog({
    roles,
    categories,
    defaultCountry,
    initialContacts,
    onClose,
}: InvitationDialogProps) {
    const { family } = useAppProps();
    const [picker, setPicker] = useState<Awaited<ReturnType<typeof getContactPicker>>>(null);
    const [choosing, setChoosing] = useState(false);
    const [notice, setNotice] = useState('');
    const [rows, setRows] = useState<Row[]>(() =>
        initialContacts?.length
            ? initialContacts.map((c) => contactRow(defaultCountry, { name: '', choices: [c] }))
            : [contactRow(defaultCountry)],
    );
    const [issues, setIssues] = useState<Record<number, string>>({});
    const [review, setReview] = useState<string[] | null>(null);
    const fileInput = useRef<HTMLInputElement>(null);
    const panel = useRef<HTMLDivElement>(null);
    const form = useForm({ role: 'member', family_category_id: '' });
    const { data, processing } = form;
    const role = roles.find((item) => item.value === data.role);
    const tier = categories.find((item) => String(item.id) === data.family_category_id);
    const plural = rows.length > 1;
    const subject = plural ? `${rows.length} invitations` : 'invitation';

    useEffect(() => {
        void getContactPicker().then((pick) => setPicker(() => pick));
    }, []);
    useEffect(() => {
        panel.current?.scrollIntoView({ block: 'start' });
        if (review) panel.current?.focus({ preventScroll: true });
    }, [review]);

    if (!family) return null;

    function updateRows(next: Row[]) {
        setRows(next);
        setIssues({});
        setNotice('');
        form.clearErrors();
        if (data.role !== 'member') form.setData('role', 'member');
    }

    async function pickContacts(read: () => Promise<InvitationContact[] | null>) {
        setNotice('');
        setChoosing(true);
        try {
            const selected = await read();
            if (!selected?.length) return;
            const keep = rows.filter((row) => row.value.trim() || row.choices.length > 1 || row.missing);
            checkSelectionSize(keep.length + selected.length);
            updateRows([...keep, ...selected.map((contact) => contactRow(defaultCountry, contact))]);
        } catch (error) {
            if (error instanceof DOMException && error.name === 'AbortError') return;
            if (picker && (error instanceof DOMException || error instanceof TypeError)) {
                setPicker(null);
                setNotice('Contacts are unavailable. Choose contact files or enter the details below.');
            } else {
                setNotice(error instanceof Error ? error.message : 'Unable to read the selected contacts.');
            }
        } finally {
            setChoosing(false);
        }
    }

    const showErrors = (messages: Record<number, string>, general = '') => {
        setIssues(messages);
        setNotice(general);
        requestAnimationFrame(() => {
            const problem = panel.current?.querySelector<HTMLElement>('[role="alert"]');
            problem?.scrollIntoView({ block: 'center' });
        });
    };

    const prepare = (event: FormEvent) => {
        event.preventDefault();
        if (processing || choosing || !role) return;
        const { contacts, issues: invalid } = reviewDestinations(rows);
        rows.forEach((row, i) => {
            if (row.choices.length > 1 && !row.value) invalid[i] = 'Choose one number or email for this contact.';
        });
        if (Object.keys(invalid).length) {
            showErrors(invalid);
            return;
        }
        form.clearErrors();
        setNotice('');
        setIssues({});
        setReview(contacts);
    };

    const send = () => {
        if (!review || !role || processing) return;
        const method = rows[0].method;
        form.transform((values) => ({
            ...(plural
                ? { contacts: review }
                : { delivery_method: method, [method === 'email' ? 'email' : 'whatsapp_phone']: review[0] }),
            role: values.role,
            family_category_id: values.family_category_id ? Number(values.family_category_id) : null,
        }));
        form.post(routes.family.settings.invitationsStore(family.slug), {
            preserveScroll: true,
            only: ['invitations', 'flash', 'errors'],
            onSuccess: onClose,
            onError: (errors) => {
                setReview(null);
                const messages: Record<number, string> = {};
                const general: string[] = [];
                for (const [field, message] of Object.entries(errors)) {
                    const index = /^contacts\.(\d+)$/.exec(field);
                    if (index) messages[Number(index[1])] = String(message);
                    else if (field === 'email' || field === 'whatsapp_phone') messages[0] = String(message);
                    else general.push(String(message));
                }
                showErrors(messages, general.join(' '));
            },
        });
    };
    const add = () => {
        updateRows([...rows, contactRow(defaultCountry)]);
        requestAnimationFrame(() => document.getElementById(`inv-contact-${rows.length}`)?.focus());
    };

    return (
        <Dialog
            open
            onClose={() => {
                if (!processing) onClose();
            }}
            title={review ? `Review ${subject}` : 'Invite family members'}
            description={`${family.name} · Valid for 7 days`}
            size="md"
            footer={
                <div className="flex flex-wrap justify-end gap-2">
                    <Button
                        variant="outline"
                        disabled={processing}
                        onClick={() => (review ? setReview(null) : onClose())}
                    >
                        {review ? 'Edit' : 'Cancel'}
                    </Button>
                    {review ? (
                        <Button
                            onClick={send}
                            loading={processing}
                            leftIcon={<Send className="size-4" aria-hidden="true" />}
                        >
                            Send {subject}
                        </Button>
                    ) : (
                        <Button type="submit" form="family-invite" disabled={choosing || processing}>
                            Review {subject}
                        </Button>
                    )}
                </div>
            }
        >
            <div ref={panel} tabIndex={-1} className="outline-none">
                {review ? (
                    <div className="space-y-4">
                        <p className="text-sm text-muted-foreground">
                            Check every address and country code. Each person receives a private invitation.
                        </p>
                        <dl className="grid grid-cols-2 gap-3 rounded-lg bg-muted/50 p-3 text-sm">
                            <div>
                                <dt className="text-xs text-muted-foreground">
                                    {plural ? 'Role for everyone' : 'Role'}
                                </dt>
                                <dd className="mt-1 font-medium">{role?.label}</dd>
                            </div>
                            <div>
                                <dt className="text-xs text-muted-foreground">Contribution tier</dt>
                                <dd className="mt-1 font-medium break-words">{tier?.name ?? 'Assign later'}</dd>
                            </div>
                        </dl>
                        {data.role !== 'member' && (
                            <Alert variant="warning">
                                Everyone listed will get {role?.label} permissions. Check each contact before sending.
                            </Alert>
                        )}
                        <ol className="divide-y divide-border rounded-lg border border-border px-3">
                            {review.map((destination, index) => {
                                const row = rows[index];
                                const Icon = row.method === 'email' ? Mail : MessageCircle;
                                return (
                                    <li key={destination} className="flex items-center gap-3 py-3 text-sm">
                                        <Icon className="size-4 shrink-0 text-primary" aria-hidden="true" />
                                        <div className="min-w-0 flex-1">
                                            <div className="flex items-baseline justify-between gap-2">
                                                {plural && <ContactLabel name={row.name} index={index} />}
                                                <span className="shrink-0 text-xs text-muted-foreground">
                                                    {channels[row.method]}
                                                </span>
                                            </div>
                                            <bdi dir="ltr" className="block font-medium break-all">
                                                {destination}
                                            </bdi>
                                            {row.method === 'whatsapp' && isLocalPhone(row.value) && (
                                                <p className="text-xs text-muted-foreground">
                                                    Local number <bdi>{row.value}</bdi>
                                                </p>
                                            )}
                                        </div>
                                    </li>
                                );
                            })}
                        </ol>
                    </div>
                ) : (
                    <form id="family-invite" onSubmit={prepare} noValidate className="space-y-4">
                        <div className="space-y-2 rounded-lg border border-primary/15 bg-primary/5 p-3">
                            <input
                                ref={fileInput}
                                type="file"
                                multiple
                                accept=".vcf,text/vcard,text/x-vcard"
                                className="hidden"
                                aria-label="Contact card files"
                                onChange={(e) => {
                                    const files = Array.from(e.target.files ?? []);
                                    e.target.value = '';
                                    if (files.length) void pickContacts(() => readContactCards(files));
                                }}
                            />
                            <Button
                                variant="outline"
                                className="w-full"
                                loading={choosing}
                                leftIcon={
                                    picker ? (
                                        <ContactRound className="size-4" aria-hidden="true" />
                                    ) : (
                                        <FileUser className="size-4" aria-hidden="true" />
                                    )
                                }
                                onClick={() => (picker ? void pickContacts(picker) : fileInput.current?.click())}
                            >
                                {picker ? 'Choose from contacts' : 'Choose contact files (.vcf)'}
                            </Button>
                            <p className="text-xs leading-relaxed text-muted-foreground">
                                Choose up to {maxInvitationContacts} people. Names stay on this device. Only the numbers
                                or emails you confirm are sent to FamilyFund.
                            </p>
                        </div>
                        {notice && (
                            <p role="alert" className="text-sm text-destructive">
                                {notice}
                            </p>
                        )}
                        <fieldset disabled={choosing} className="min-w-0 space-y-3">
                            {rows.map((row, index) => (
                                <ContactRow
                                    key={index}
                                    row={row}
                                    index={index}
                                    error={issues[index]}
                                    change={(patch) =>
                                        updateRows(rows.map((r, i) => (i === index ? { ...r, ...patch } : r)))
                                    }
                                    remove={plural ? () => updateRows(rows.filter((_, i) => i !== index)) : undefined}
                                />
                            ))}
                            {rows.length < maxInvitationContacts && (
                                <Button
                                    variant="outline"
                                    size="sm"
                                    onClick={add}
                                    leftIcon={<Plus className="size-4" aria-hidden="true" />}
                                >
                                    Add another contact
                                </Button>
                            )}
                        </fieldset>
                        <div className="grid gap-4 border-t border-border pt-4 sm:grid-cols-2">
                            <div className="min-w-0 space-y-1.5">
                                <Label htmlFor="inv-role">{plural ? 'Role for everyone' : 'Role'}</Label>
                                <Select
                                    id="inv-role"
                                    value={data.role}
                                    disabled={roles.length === 1}
                                    onChange={(e) => form.setData('role', e.target.value)}
                                >
                                    {roles.map((option) => (
                                        <option key={option.value} value={option.value}>
                                            {option.label}
                                        </option>
                                    ))}
                                </Select>
                            </div>
                            <div className="min-w-0 space-y-1.5">
                                <Label htmlFor="inv-cat">Contribution tier</Label>
                                <Select
                                    id="inv-cat"
                                    value={data.family_category_id}
                                    onChange={(e) => form.setData('family_category_id', e.target.value)}
                                >
                                    <option value="">Assign later</option>
                                    {categories.map((cat) => (
                                        <option key={cat.id} value={String(cat.id)}>
                                            {cat.name} ({formatCurrency(cat.monthly_amount, family.currency)}/mo)
                                        </option>
                                    ))}
                                </Select>
                            </div>
                        </div>
                    </form>
                )}
            </div>
        </Dialog>
    );
}
