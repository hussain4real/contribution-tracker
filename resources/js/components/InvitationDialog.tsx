import { useForm } from '@inertiajs/react';
import { ContactRound, FileUser, Mail, MessageCircle, Send } from 'lucide-react';
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Alert, Button, Dialog, Input, Label, Select } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import {
    getContactPicker,
    phoneForInvitation,
    readContactCard,
    type InvitationDestination,
} from '@/lib/invitationContacts';
import { routes } from '@/lib/routes';
import { formatCurrency } from '@/lib/utils';

export interface InvitationOptions {
    roles: Array<{ value: string; label: string }>;
    categories: Array<{ id: number; name: string; monthly_amount: number }>;
}

interface InvitationDialogProps extends InvitationOptions {
    onClose: () => void;
}

type Method = InvitationDestination['method'];

const channels = { email: 'Email', whatsapp: 'WhatsApp' };

export function InvitationDialog({ roles, categories, onClose }: InvitationDialogProps) {
    const { family } = useAppProps();
    const [picker, setPicker] = useState<Awaited<ReturnType<typeof getContactPicker>>>(null);
    const [choosing, setChoosing] = useState(false);
    const [choices, setChoices] = useState<InvitationDestination[]>([]);
    const [notice, setNotice] = useState('');
    const [reviewing, setReviewing] = useState(false);
    const fileInput = useRef<HTMLInputElement>(null);
    const form = useForm({
        delivery_method: 'email' as Method,
        email: '',
        whatsapp_phone: '',
        role: 'member',
        family_category_id: '',
    });
    const { data, errors, processing } = form;
    const field = data.delivery_method === 'email' ? 'email' : 'whatsapp_phone';
    const role = roles.find((item) => item.value === data.role);
    const tier = categories.find((item) => String(item.id) === data.family_category_id);

    useEffect(() => {
        void getContactPicker().then((pick) => setPicker(() => pick));
    }, []);

    if (!family) return null;

    const select = ({ method, value }: InvitationDestination) => {
        form.clearErrors();
        form.setData({
            ...data,
            delivery_method: method,
            email: method === 'email' ? value : '',
            whatsapp_phone: method === 'whatsapp' ? value : '',
            role: value || data[field] ? 'member' : data.role,
        });
        setChoices([]);
        setNotice('');
    };

    async function pickContact(read: () => Promise<InvitationDestination[] | null>) {
        setNotice('');
        setChoosing(true);
        try {
            const destinations = await read();
            if (!destinations) return;
            if (destinations.length === 0) {
                setNotice('No usable phone number or email was shared. Try another contact or enter it below.');
            } else if (destinations.length === 1) {
                select(destinations[0]);
            } else {
                setChoices(destinations);
            }
        } catch (error) {
            if (error instanceof DOMException && error.name === 'AbortError') return;
            if (picker) {
                setPicker(null);
                setNotice('Contacts are unavailable. Choose a contact file or enter the details below.');
            } else {
                setNotice(
                    error instanceof Error && !(error instanceof DOMException)
                        ? error.message
                        : 'Unable to read this contact file.',
                );
            }
        } finally {
            setChoosing(false);
        }
    }

    const review = (event: FormEvent) => {
        event.preventDefault();
        if (processing || choosing || !role) return;
        const destination =
            field === 'email' ? data.email.trim().toLowerCase() : phoneForInvitation(data.whatsapp_phone);
        if (field === 'whatsapp_phone' && !/^\+[1-9]\d{6,14}$/.test(destination)) {
            form.setError(field, 'Add the country code, for example +2348012345678.');
            return;
        }
        form.clearErrors();
        form.setData(field, destination);
        setReviewing(true);
    };

    const send = () => {
        if (!reviewing || !role || processing) return;
        form.transform((values) => ({
            delivery_method: values.delivery_method,
            [field]: values[field],
            role: values.role,
            family_category_id: values.family_category_id ? Number(values.family_category_id) : null,
        }));
        form.post(routes.family.settings.invitationsStore(family.slug), {
            preserveScroll: true,
            only: ['invitations', 'flash', 'errors'],
            onSuccess: onClose,
            onError: () => setReviewing(false),
        });
    };

    return (
        <Dialog
            open
            onClose={() => {
                if (!processing) onClose();
            }}
            title={reviewing ? 'Review invitation' : 'Invite a family member'}
            description={`${family.name} · Valid for 7 days`}
            size="md"
        >
            {reviewing ? (
                <div className="space-y-4">
                    <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-4 text-sm">
                        <div>
                            <p className="text-xs font-medium text-muted-foreground">
                                Send by {channels[data.delivery_method]}
                            </p>
                            <p className="mt-1 font-semibold break-all" dir="ltr">
                                {data[field]}
                            </p>
                        </div>
                        <dl className="grid grid-cols-2 gap-3 border-t border-border pt-3">
                            <div>
                                <dt className="text-xs text-muted-foreground">Role</dt>
                                <dd className="mt-1 font-medium">{role?.label}</dd>
                            </div>
                            <div>
                                <dt className="text-xs text-muted-foreground">Contribution tier</dt>
                                <dd className="mt-1 font-medium break-words">{tier?.name ?? 'Assign later'}</dd>
                            </div>
                        </dl>
                    </div>
                    {data.role !== 'member' && (
                        <Alert variant="warning">
                            This invitation gives the recipient {role?.label} permissions. Check the contact before
                            sending.
                        </Alert>
                    )}
                    <div className="flex flex-wrap justify-end gap-2">
                        <Button variant="outline" disabled={processing} onClick={() => setReviewing(false)}>
                            Edit
                        </Button>
                        <Button
                            onClick={send}
                            loading={processing}
                            leftIcon={<Send className="h-4 w-4" aria-hidden="true" />}
                        >
                            Send invitation
                        </Button>
                    </div>
                </div>
            ) : choices.length ? (
                <div className="space-y-3">
                    <p className="text-sm font-medium">Which contact detail should we use?</p>
                    {choices.map((item) => {
                        const Icon = item.method === 'email' ? Mail : MessageCircle;
                        return (
                            <button
                                type="button"
                                key={item.value}
                                onClick={() => select(item)}
                                className="flex w-full cursor-pointer items-center gap-3 rounded-lg border border-border p-3 text-left text-sm hover:border-primary/50 hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
                            >
                                <Icon className="h-5 w-5 shrink-0 text-primary" aria-hidden="true" />
                                <span className="min-w-0 break-all">
                                    <span className="block text-xs text-muted-foreground">{channels[item.method]}</span>
                                    {item.value}
                                </span>
                            </button>
                        );
                    })}
                    <Button variant="outline" onClick={() => setChoices([])}>
                        Back
                    </Button>
                </div>
            ) : (
                <form onSubmit={review} className="space-y-4">
                    <div className="space-y-2 rounded-lg border border-primary/15 bg-primary/5 p-3">
                        <input
                            ref={fileInput}
                            type="file"
                            accept=".vcf,text/vcard,text/x-vcard"
                            className="hidden"
                            aria-label="Contact card file"
                            onChange={(event) => {
                                const file = event.target.files?.[0];
                                event.target.value = '';
                                if (file) void pickContact(() => readContactCard(file));
                            }}
                        />
                        <Button
                            variant="outline"
                            className="w-full"
                            loading={choosing}
                            leftIcon={
                                picker ? (
                                    <ContactRound className="h-4 w-4" aria-hidden="true" />
                                ) : (
                                    <FileUser className="h-4 w-4" aria-hidden="true" />
                                )
                            }
                            onClick={() => (picker ? void pickContact(picker) : fileInput.current?.click())}
                        >
                            {picker ? 'Choose from contacts' : 'Choose a contact file (.vcf)'}
                        </Button>
                        <p className="text-xs leading-relaxed text-muted-foreground">
                            {picker
                                ? 'Choose one person. Only the number or email you confirm is sent to FamilyFund.'
                                : 'Share one contact from your Contacts app and save it as a file, or paste their details below. The file stays on this device.'}
                        </p>
                        {notice && (
                            <p role="status" className="text-sm text-foreground">
                                {notice}
                            </p>
                        )}
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="inv-method" required>
                            Send by
                        </Label>
                        <Select
                            id="inv-method"
                            value={data.delivery_method}
                            onChange={(event) => select({ method: event.target.value as Method, value: '' })}
                        >
                            <option value="email">Email</option>
                            <option value="whatsapp">WhatsApp</option>
                        </Select>
                        <InputError message={errors.delivery_method} />
                    </div>
                    <div className="space-y-1.5">
                        <Label htmlFor="inv-contact" required>
                            {field === 'email' ? 'Email address' : 'WhatsApp number'}
                        </Label>
                        <Input
                            id="inv-contact"
                            dir="ltr"
                            autoComplete="off"
                            type={field === 'email' ? 'email' : 'tel'}
                            required
                            value={data[field]}
                            onChange={(event) => {
                                form.clearErrors(field);
                                form.setData(field, event.target.value);
                            }}
                            placeholder={field === 'email' ? 'member@example.com' : '+2348012345678'}
                            invalid={Boolean(errors[field])}
                        />
                        {field === 'whatsapp_phone' && !errors[field] && (
                            <p className="text-xs text-muted-foreground">Include the + and country code.</p>
                        )}
                        <InputError message={errors[field]} />
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <div className="space-y-1.5">
                            <Label htmlFor="inv-role">Role</Label>
                            <Select
                                id="inv-role"
                                value={data.role}
                                disabled={roles.length === 1}
                                onChange={(event) => form.setData('role', event.target.value)}
                            >
                                {roles.map((option) => (
                                    <option key={option.value} value={option.value}>
                                        {option.label}
                                    </option>
                                ))}
                            </Select>
                            <InputError message={errors.role} />
                        </div>
                        <div className="space-y-1.5">
                            <Label htmlFor="inv-cat">Contribution tier</Label>
                            <Select
                                id="inv-cat"
                                value={data.family_category_id}
                                onChange={(event) => form.setData('family_category_id', event.target.value)}
                            >
                                <option value="">Assign later</option>
                                {categories.map((cat) => (
                                    <option key={cat.id} value={String(cat.id)}>
                                        {cat.name} ({formatCurrency(cat.monthly_amount, family.currency)}/mo)
                                    </option>
                                ))}
                            </Select>
                            <InputError message={errors.family_category_id} />
                        </div>
                    </div>
                    <div className="flex flex-wrap justify-end gap-2 pt-1">
                        <Button variant="outline" onClick={onClose}>
                            Cancel
                        </Button>
                        <Button type="submit" disabled={choosing || processing}>
                            Review invitation
                        </Button>
                    </div>
                </form>
            )}
        </Dialog>
    );
}
