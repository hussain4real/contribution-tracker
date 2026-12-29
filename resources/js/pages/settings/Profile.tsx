import { router, useForm } from '@inertiajs/react';
import { CheckCircle2, MessageCircle, Trash2 } from 'lucide-react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    Dialog,
    DialogFooter,
    Input,
    Label,
} from '@/components/ui';
import { WhatsAppAssistant } from '@/components/WhatsAppAssistant';
import { useAppProps } from '@/hooks/useAppProps';
import { SettingsLayout } from '@/layouts/SettingsLayout';
import { routes } from '@/lib/routes';

interface ProfileProps {
    mustVerifyEmail?: boolean;
    status?: string | null;
}

export default function Profile({ mustVerifyEmail = true, status }: ProfileProps) {
    const { auth, impersonating } = useAppProps();
    const user = auth.user;

    const [sendingVerification, setSendingVerification] = useState(false);
    const [showCodeStep, setShowCodeStep] = useState(status === 'whatsapp-code-sent');
    const [removeWhatsAppOpen, setRemoveWhatsAppOpen] = useState(false);
    const [removingWhatsApp, setRemovingWhatsApp] = useState(false);
    const [deleteDialogOpen, setDeleteDialogOpen] = useState(false);

    const profileForm = useForm({
        name: user?.name ?? '',
        email: user?.email ?? '',
    });

    const sendCodeForm = useForm({
        whatsapp_phone: user?.whatsapp_phone ?? '',
    });

    const verifyCodeForm = useForm({
        code: '',
    });

    const deleteForm = useForm({
        password: '',
    });

    const handleProfileSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        profileForm.patch(routes.settings.profile.update(), {
            preserveScroll: true,
        });
    };

    const handleResendVerification = () => {
        setSendingVerification(true);
        router.post(
            routes.verification.send(),
            {},
            {
                preserveScroll: true,
                onFinish: () => setSendingVerification(false),
            },
        );
    };

    const handleSendWhatsAppCode = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        sendCodeForm.post(routes.settings.whatsapp.sendCode(), {
            preserveScroll: true,
            onSuccess: () => setShowCodeStep(true),
        });
    };

    const handleVerifyWhatsAppCode = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        verifyCodeForm.post(routes.settings.whatsapp.verify(), {
            preserveScroll: true,
            onSuccess: () => {
                verifyCodeForm.reset('code');
                setShowCodeStep(false);
            },
        });
    };

    const handleRemoveWhatsApp = () => {
        setRemovingWhatsApp(true);
        router.delete(routes.settings.whatsapp.destroy(), {
            preserveScroll: true,
            onFinish: () => {
                setRemovingWhatsApp(false);
                setRemoveWhatsAppOpen(false);
            },
        });
    };

    const handleDeleteAccount = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        deleteForm.delete(routes.settings.profile.destroy(), {
            preserveScroll: true,
            onFinish: () => deleteForm.reset('password'),
        });
    };

    const emailNeedsVerification = Boolean(mustVerifyEmail && user && !user.email_verified_at);
    const whatsAppVerified = Boolean(user?.whatsapp_phone && user?.whatsapp_verified_at);

    return (
        <SettingsLayout title="Profile" activeTab="profile">
            <div className="space-y-6">
                {/* Profile details */}
                <Card>
                    <CardHeader>
                        <CardTitle as="h2">Profile information</CardTitle>
                        <CardDescription>Update your display name and account email address.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form onSubmit={handleProfileSubmit} className="space-y-4">
                            <div>
                                <Label htmlFor="name" required>
                                    Full name
                                </Label>
                                <Input
                                    id="name"
                                    name="name"
                                    type="text"
                                    autoComplete="name"
                                    required
                                    value={profileForm.data.name}
                                    onChange={(e) => profileForm.setData('name', e.target.value)}
                                    invalid={Boolean(profileForm.errors.name)}
                                    className="mt-1.5"
                                />
                                <InputError message={profileForm.errors.name} />
                            </div>

                            <div>
                                <Label htmlFor="email" required>
                                    Email address
                                </Label>
                                <Input
                                    id="email"
                                    name="email"
                                    type="email"
                                    autoComplete="email"
                                    required
                                    value={profileForm.data.email}
                                    onChange={(e) => profileForm.setData('email', e.target.value)}
                                    invalid={Boolean(profileForm.errors.email)}
                                    className="mt-1.5"
                                />
                                <InputError message={profileForm.errors.email} />
                            </div>

                            {emailNeedsVerification && (
                                <Alert variant="warning">
                                    <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                                        <span>Your email address is unverified.</span>
                                        <Button
                                            type="button"
                                            size="sm"
                                            variant="outline"
                                            loading={sendingVerification}
                                            onClick={handleResendVerification}
                                        >
                                            Resend link
                                        </Button>
                                    </div>
                                </Alert>
                            )}

                            {status === 'verification-link-sent' && (
                                <Alert variant="success">
                                    A new verification link has been sent to your email address.
                                </Alert>
                            )}

                            <div className="flex items-center gap-3 pt-1">
                                <Button type="submit" loading={profileForm.processing}>
                                    Save changes
                                </Button>
                                {profileForm.recentlySuccessful && (
                                    <span className="inline-flex items-center gap-1 text-xs font-medium text-primary">
                                        <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                                        Saved
                                    </span>
                                )}
                            </div>
                        </form>
                    </CardContent>
                </Card>

                {/* WhatsApp verification */}
                <Card>
                    <CardHeader>
                        <div className="flex items-center justify-between gap-2">
                            <CardTitle as="h2" className="flex items-center gap-2">
                                <MessageCircle className="h-4 w-4 text-primary" aria-hidden="true" />
                                <span>WhatsApp number</span>
                            </CardTitle>
                            {whatsAppVerified ? (
                                <Badge variant="success">Verified</Badge>
                            ) : (
                                <Badge variant="secondary">Not verified</Badge>
                            )}
                        </div>
                        <CardDescription>
                            Verify your international WhatsApp number to receive contribution reminders and receipts.
                        </CardDescription>
                    </CardHeader>

                    <CardContent className="space-y-4">
                        {status === 'whatsapp-verified' && (
                            <Alert variant="success">Your WhatsApp number has been verified.</Alert>
                        )}
                        {status === 'whatsapp-removed' && (
                            <Alert variant="info">Your WhatsApp number has been removed.</Alert>
                        )}
                        {status === 'whatsapp-code-sent' && (
                            <Alert variant="info">We sent a 6-digit verification code to your WhatsApp number.</Alert>
                        )}

                        {whatsAppVerified ? (
                            <div className="flex flex-col gap-3 rounded-lg border border-border bg-muted/40 p-4 sm:flex-row sm:items-center sm:justify-between">
                                <div>
                                    <p className="text-xs font-medium text-muted-foreground">Verified number</p>
                                    <p className="mt-0.5 font-mono text-sm font-semibold text-foreground">
                                        {user?.whatsapp_phone}
                                    </p>
                                </div>
                                <Button
                                    type="button"
                                    variant="outline"
                                    size="sm"
                                    leftIcon={<Trash2 className="h-3.5 w-3.5" />}
                                    onClick={() => setRemoveWhatsAppOpen(true)}
                                >
                                    Remove
                                </Button>
                            </div>
                        ) : (
                            <form onSubmit={handleSendWhatsAppCode} className="space-y-3">
                                <div>
                                    <Label htmlFor="whatsapp_phone" required>
                                        WhatsApp phone (E.164 format)
                                    </Label>
                                    <div className="mt-1.5 flex flex-col gap-2 sm:flex-row">
                                        <Input
                                            id="whatsapp_phone"
                                            name="whatsapp_phone"
                                            type="tel"
                                            placeholder="+2348012345678"
                                            required
                                            value={sendCodeForm.data.whatsapp_phone}
                                            onChange={(e) => sendCodeForm.setData('whatsapp_phone', e.target.value)}
                                            invalid={Boolean(sendCodeForm.errors.whatsapp_phone)}
                                        />
                                        <Button
                                            type="submit"
                                            variant="outline"
                                            className="shrink-0"
                                            loading={sendCodeForm.processing}
                                        >
                                            Send code
                                        </Button>
                                    </div>
                                    <InputError message={sendCodeForm.errors.whatsapp_phone} />
                                </div>
                            </form>
                        )}

                        {!whatsAppVerified && showCodeStep && (
                            <form
                                onSubmit={handleVerifyWhatsAppCode}
                                className="space-y-3 rounded-lg border border-border bg-muted/30 p-4"
                            >
                                <div>
                                    <Label htmlFor="whatsapp_code" required>
                                        6-digit verification code
                                    </Label>
                                    <div className="mt-1.5 flex flex-col gap-2 sm:flex-row">
                                        <Input
                                            id="whatsapp_code"
                                            name="code"
                                            type="text"
                                            inputMode="numeric"
                                            maxLength={6}
                                            placeholder="000000"
                                            required
                                            value={verifyCodeForm.data.code}
                                            onChange={(e) => verifyCodeForm.setData('code', e.target.value)}
                                            invalid={Boolean(verifyCodeForm.errors.code)}
                                            className="font-mono tracking-widest tabular-money"
                                        />
                                        <Button type="submit" className="shrink-0" loading={verifyCodeForm.processing}>
                                            Verify code
                                        </Button>
                                    </div>
                                    <InputError message={verifyCodeForm.errors.code} />
                                </div>
                            </form>
                        )}
                        {user && !impersonating && (
                            <WhatsAppAssistant
                                key={`${user.id}-${user.whatsapp_verified_at}`}
                                userId={user.id}
                                verified={whatsAppVerified}
                            />
                        )}
                    </CardContent>
                </Card>

                {/* Danger zone */}
                <Card className="border-destructive/30">
                    <CardHeader>
                        <CardTitle as="h2" className="text-destructive">
                            Delete account
                        </CardTitle>
                        <CardDescription>
                            Permanently delete your personal account. Accounts with contribution history cannot be
                            deleted directly to preserve shared family audit totals.
                        </CardDescription>
                    </CardHeader>
                    <CardContent>
                        <Button
                            type="button"
                            variant="destructive"
                            onClick={() => {
                                deleteForm.clearErrors();
                                deleteForm.reset('password');
                                setDeleteDialogOpen(true);
                            }}
                        >
                            Delete account
                        </Button>
                    </CardContent>
                </Card>
            </div>

            <ConfirmDialog
                open={removeWhatsAppOpen}
                onClose={() => setRemoveWhatsAppOpen(false)}
                onConfirm={handleRemoveWhatsApp}
                title="Remove WhatsApp number?"
                description="This disconnects WhatsApp Assistant and stops WhatsApp reminders and receipts until you verify a number again."
                confirmLabel="Remove number"
                destructive
                loading={removingWhatsApp}
            />

            <Dialog
                open={deleteDialogOpen}
                onClose={() => setDeleteDialogOpen(false)}
                title="Delete your account"
                description="Enter your current password to confirm permanent account deletion."
                size="sm"
            >
                <form id="delete-account-form" onSubmit={handleDeleteAccount} className="space-y-4">
                    <div>
                        <Label htmlFor="delete_password" required>
                            Current password
                        </Label>
                        <Input
                            id="delete_password"
                            name="password"
                            type="password"
                            autoComplete="current-password"
                            required
                            value={deleteForm.data.password}
                            onChange={(e) => deleteForm.setData('password', e.target.value)}
                            invalid={Boolean(deleteForm.errors.password)}
                            className="mt-1.5"
                        />
                        <InputError message={deleteForm.errors.password} />
                    </div>
                    <DialogFooter className="-mx-6 -mb-5">
                        <Button
                            type="button"
                            variant="outline"
                            onClick={() => setDeleteDialogOpen(false)}
                            disabled={deleteForm.processing}
                        >
                            Cancel
                        </Button>
                        <Button type="submit" variant="destructive" loading={deleteForm.processing}>
                            Confirm deletion
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </SettingsLayout>
    );
}
