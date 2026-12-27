import { router, useForm } from '@inertiajs/react';
import { Check, CheckCircle2, Copy, Eye, EyeOff, KeyRound, Plus, RefreshCw, ShieldCheck, Trash2 } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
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
    EmptyState,
    Input,
    Label,
} from '@/components/ui';
import { SettingsLayout } from '@/layouts/SettingsLayout';
import { routes } from '@/lib/routes';
import { formatDateTime } from '@/lib/utils';

interface PasskeyItem {
    id: number;
    name: string;
    authenticator: string;
    created_at: string;
    last_used_at: string | null;
}

interface SecurityProps {
    canManageTwoFactor?: boolean;
    canManagePasskeys?: boolean;
    passkeys?: PasskeyItem[];
    passwordRules?: string;
    twoFactorEnabled?: boolean;
    requiresConfirmation?: boolean;
}

interface RegistrationOptionsResponse {
    challenge: string;
    rp: { name: string; id: string };
    user: { id: string; name: string; displayName: string };
    pubKeyCredParams: PublicKeyCredentialParameters[];
    excludeCredentials?: { type: PublicKeyCredentialType; id: string }[];
    authenticatorSelection?: AuthenticatorSelectionCriteria;
    attestation?: AttestationConveyancePreference;
    timeout?: number;
}

function getXsrfToken(): string | null {
    if (typeof document === 'undefined') return null;
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : null;
}

function jsonHeaders(): Record<string, string> {
    const headers: Record<string, string> = {
        Accept: 'application/json',
        'Content-Type': 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
    };
    const xsrf = getXsrfToken();
    if (xsrf) headers['X-XSRF-TOKEN'] = xsrf;
    return headers;
}

function base64UrlToBuffer(base64Url: string): ArrayBuffer {
    const padded = base64Url
        .replace(/-/g, '+')
        .replace(/_/g, '/')
        .padEnd(Math.ceil(base64Url.length / 4) * 4, '=');
    const binary = window.atob(padded);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) {
        bytes[i] = binary.charCodeAt(i);
    }
    return bytes.buffer;
}

function bufferToBase64Url(buffer: ArrayBuffer): string {
    const bytes = new Uint8Array(buffer);
    let binary = '';
    for (let i = 0; i < bytes.byteLength; i++) {
        binary += String.fromCharCode(bytes[i]);
    }
    return window.btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

async function extractErrorMessage(response: Response, fallback: string): Promise<string> {
    try {
        const body = (await response.json()) as {
            message?: string;
            errors?: Record<string, string | string[]>;
        };
        if (body.errors) {
            const first = Object.values(body.errors)[0];
            if (Array.isArray(first) && first[0]) return first[0];
            if (typeof first === 'string' && first) return first;
        }
        if (body.message) return body.message;
    } catch {
        // Non-JSON response
    }
    return fallback;
}

export default function Security({
    canManageTwoFactor = true,
    canManagePasskeys = true,
    passkeys = [],
    twoFactorEnabled = false,
}: SecurityProps) {
    // Password update
    const passwordForm = useForm({
        current_password: '',
        password: '',
        password_confirmation: '',
    });

    const handlePasswordSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        passwordForm.put(routes.settings.security.passwordUpdate(), {
            preserveScroll: true,
            onSuccess: () => passwordForm.reset(),
            onError: () => passwordForm.reset('password', 'password_confirmation'),
        });
    };

    // 2FA TOTP state
    const [setupSecret, setSetupSecret] = useState<string | null>(null);
    const [setupUri, setSetupUri] = useState<string | null>(null);
    const [confirmCode, setConfirmCode] = useState('');
    const [twoFactorLoading, setTwoFactorLoading] = useState(false);
    const [twoFactorError, setTwoFactorError] = useState<string | null>(null);
    const [twoFactorSuccess, setTwoFactorSuccess] = useState<string | null>(null);
    const [copiedField, setCopiedField] = useState<'secret' | 'codes' | null>(null);
    const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
    const [showRecoveryCodes, setShowRecoveryCodes] = useState(false);
    const [disableTwoFactorOpen, setDisableTwoFactorOpen] = useState(false);

    // Passkeys state
    const [passkeySupported, setPasskeySupported] = useState(false);
    const [addPasskeyOpen, setAddPasskeyOpen] = useState(false);
    const [passkeyName, setPasskeyName] = useState('');
    const [passkeyLoading, setPasskeyLoading] = useState(false);
    const [passkeyError, setPasskeyError] = useState<string | null>(null);
    const [passkeySuccess, setPasskeySuccess] = useState<string | null>(null);
    const [passkeyToDelete, setPasskeyToDelete] = useState<PasskeyItem | null>(null);
    const [deletingPasskey, setDeletingPasskey] = useState(false);

    useEffect(() => {
        setPasskeySupported(
            typeof window !== 'undefined' && Boolean(window.PublicKeyCredential && navigator.credentials),
        );
    }, []);

    const copyText = async (value: string, field: 'secret' | 'codes') => {
        try {
            await navigator.clipboard.writeText(value);
            setCopiedField(field);
            setTimeout(() => setCopiedField(null), 2000);
        } catch {
            // Ignore clipboard errors
        }
    };

    const handleEnableTwoFactor = async () => {
        setTwoFactorError(null);
        setTwoFactorSuccess(null);
        setTwoFactorLoading(true);
        try {
            const res = await fetch(routes.settings.security.twoFactorEnable(), {
                method: 'POST',
                credentials: 'same-origin',
                headers: jsonHeaders(),
            });
            if (!res.ok) {
                throw new Error(await extractErrorMessage(res, 'Could not start two-factor setup.'));
            }
            const payload = (await res.json()) as { secret: string; qr_uri: string };
            setSetupSecret(payload.secret);
            setSetupUri(payload.qr_uri);
            setConfirmCode('');
        } catch (err) {
            setTwoFactorError(err instanceof Error ? err.message : 'Could not enable two-factor authentication.');
        } finally {
            setTwoFactorLoading(false);
        }
    };

    const handleConfirmTwoFactor = async (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        setTwoFactorError(null);
        setTwoFactorSuccess(null);
        setTwoFactorLoading(true);
        try {
            const res = await fetch(routes.settings.security.twoFactorConfirm(), {
                method: 'POST',
                credentials: 'same-origin',
                headers: jsonHeaders(),
                body: JSON.stringify({ code: confirmCode.trim() }),
            });
            if (!res.ok) {
                throw new Error(await extractErrorMessage(res, 'The verification code was invalid.'));
            }
            setSetupSecret(null);
            setSetupUri(null);
            setConfirmCode('');
            setTwoFactorSuccess('Two-factor authentication is now enabled.');
            router.reload({ only: ['twoFactorEnabled'] });
            await loadRecoveryCodes();
            setShowRecoveryCodes(true);
        } catch (err) {
            setTwoFactorError(err instanceof Error ? err.message : 'Could not confirm two-factor authentication.');
        } finally {
            setTwoFactorLoading(false);
        }
    };

    const loadRecoveryCodes = async () => {
        setTwoFactorError(null);
        const res = await fetch(routes.settings.security.recoveryCodes(), {
            method: 'GET',
            credentials: 'same-origin',
            headers: { Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest' },
        });
        if (!res.ok) {
            throw new Error(await extractErrorMessage(res, 'Could not load recovery codes.'));
        }
        const codes = (await res.json()) as string[];
        setRecoveryCodes(codes);
    };

    const handleToggleRecoveryCodes = async () => {
        if (showRecoveryCodes) {
            setShowRecoveryCodes(false);
            return;
        }
        setTwoFactorLoading(true);
        try {
            await loadRecoveryCodes();
            setShowRecoveryCodes(true);
        } catch (err) {
            setTwoFactorError(err instanceof Error ? err.message : 'Could not load recovery codes.');
        } finally {
            setTwoFactorLoading(false);
        }
    };

    const handleRegenerateRecoveryCodes = async () => {
        setTwoFactorError(null);
        setTwoFactorSuccess(null);
        setTwoFactorLoading(true);
        try {
            const res = await fetch(routes.settings.security.recoveryCodesRegenerate(), {
                method: 'POST',
                credentials: 'same-origin',
                headers: jsonHeaders(),
            });
            if (!res.ok) {
                throw new Error(await extractErrorMessage(res, 'Could not regenerate recovery codes.'));
            }
            const codes = (await res.json()) as string[];
            setRecoveryCodes(codes);
            setShowRecoveryCodes(true);
            setTwoFactorSuccess('New recovery codes generated. Save them in a secure place.');
        } catch (err) {
            setTwoFactorError(err instanceof Error ? err.message : 'Could not regenerate recovery codes.');
        } finally {
            setTwoFactorLoading(false);
        }
    };

    const handleDisableTwoFactor = () => {
        setTwoFactorLoading(true);
        router.delete(routes.settings.security.twoFactorDisable(), {
            preserveScroll: true,
            onSuccess: () => {
                setSetupSecret(null);
                setSetupUri(null);
                setRecoveryCodes(null);
                setShowRecoveryCodes(false);
                setTwoFactorSuccess('Two-factor authentication has been disabled.');
            },
            onFinish: () => {
                setTwoFactorLoading(false);
                setDisableTwoFactorOpen(false);
            },
        });
    };

    const handleRegisterPasskey = async (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        const trimmedName = passkeyName.trim();
        if (!trimmedName) {
            setPasskeyError('Give this passkey a recognizable name.');
            return;
        }

        setPasskeyError(null);
        setPasskeySuccess(null);
        setPasskeyLoading(true);

        try {
            const optionsRes = await fetch(routes.passkeys.registerOptions(), {
                method: 'POST',
                credentials: 'same-origin',
                headers: jsonHeaders(),
            });
            if (!optionsRes.ok) {
                throw new Error(await extractErrorMessage(optionsRes, 'Could not start passkey registration.'));
            }
            const options = (await optionsRes.json()) as RegistrationOptionsResponse;

            const publicKey: PublicKeyCredentialCreationOptions = {
                challenge: base64UrlToBuffer(options.challenge),
                rp: options.rp,
                user: {
                    id: base64UrlToBuffer(options.user.id),
                    name: options.user.name,
                    displayName: options.user.displayName,
                },
                pubKeyCredParams: options.pubKeyCredParams,
                excludeCredentials: options.excludeCredentials?.map((cred) => ({
                    type: cred.type,
                    id: base64UrlToBuffer(cred.id),
                })),
                authenticatorSelection: options.authenticatorSelection,
                attestation: options.attestation,
                timeout: options.timeout,
            };

            const credential = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null;
            if (!credential) {
                throw new Error('Passkey registration was cancelled.');
            }

            const response = credential.response as AuthenticatorAttestationResponse;
            const transports = typeof response.getTransports === 'function' ? response.getTransports() : undefined;

            const storeRes = await fetch(routes.passkeys.register(), {
                method: 'POST',
                credentials: 'same-origin',
                headers: jsonHeaders(),
                body: JSON.stringify({
                    name: trimmedName,
                    credential: {
                        id: credential.id,
                        rawId: bufferToBase64Url(credential.rawId),
                        type: credential.type,
                        response: {
                            clientDataJSON: bufferToBase64Url(response.clientDataJSON),
                            attestationObject: bufferToBase64Url(response.attestationObject),
                            transports,
                        },
                    },
                }),
            });

            if (!storeRes.ok) {
                throw new Error(await extractErrorMessage(storeRes, 'Could not save passkey.'));
            }

            setPasskeyName('');
            setAddPasskeyOpen(false);
            setPasskeySuccess(`Passkey "${trimmedName}" added.`);
            router.reload({ only: ['passkeys'] });
        } catch (err) {
            if (err instanceof DOMException && err.name === 'NotAllowedError') {
                setPasskeyError('Passkey registration was cancelled or timed out.');
            } else if (err instanceof DOMException && err.name === 'InvalidStateError') {
                setPasskeyError('This authenticator already has a passkey registered for your account.');
            } else {
                setPasskeyError(err instanceof Error ? err.message : 'Unable to register passkey.');
            }
        } finally {
            setPasskeyLoading(false);
        }
    };

    const handleDeletePasskey = () => {
        if (!passkeyToDelete) return;
        setDeletingPasskey(true);
        router.delete(routes.passkeys.destroy(passkeyToDelete.id), {
            preserveScroll: true,
            onSuccess: () => {
                setPasskeySuccess(`Passkey "${passkeyToDelete.name}" removed.`);
            },
            onFinish: () => {
                setDeletingPasskey(false);
                setPasskeyToDelete(null);
            },
        });
    };

    return (
        <SettingsLayout title="Security" activeTab="security">
            <div className="space-y-6">
                {/* Password */}
                <Card>
                    <CardHeader>
                        <CardTitle>Update password</CardTitle>
                        <CardDescription>Use a strong password of at least 8 characters.</CardDescription>
                    </CardHeader>
                    <CardContent>
                        <form onSubmit={handlePasswordSubmit} className="space-y-4">
                            <div>
                                <Label htmlFor="current_password" required>
                                    Current password
                                </Label>
                                <Input
                                    id="current_password"
                                    name="current_password"
                                    type="password"
                                    autoComplete="current-password"
                                    required
                                    value={passwordForm.data.current_password}
                                    onChange={(e) => passwordForm.setData('current_password', e.target.value)}
                                    invalid={Boolean(passwordForm.errors.current_password)}
                                    className="mt-1.5"
                                />
                                <InputError message={passwordForm.errors.current_password} />
                            </div>

                            <div>
                                <Label htmlFor="password" required>
                                    New password
                                </Label>
                                <Input
                                    id="password"
                                    name="password"
                                    type="password"
                                    autoComplete="new-password"
                                    required
                                    minLength={8}
                                    value={passwordForm.data.password}
                                    onChange={(e) => passwordForm.setData('password', e.target.value)}
                                    invalid={Boolean(passwordForm.errors.password)}
                                    className="mt-1.5"
                                />
                                <InputError message={passwordForm.errors.password} />
                            </div>

                            <div>
                                <Label htmlFor="password_confirmation" required>
                                    Confirm new password
                                </Label>
                                <Input
                                    id="password_confirmation"
                                    name="password_confirmation"
                                    type="password"
                                    autoComplete="new-password"
                                    required
                                    minLength={8}
                                    value={passwordForm.data.password_confirmation}
                                    onChange={(e) => passwordForm.setData('password_confirmation', e.target.value)}
                                    invalid={Boolean(passwordForm.errors.password_confirmation)}
                                    className="mt-1.5"
                                />
                                <InputError message={passwordForm.errors.password_confirmation} />
                            </div>

                            <div className="flex items-center gap-3 pt-1">
                                <Button type="submit" loading={passwordForm.processing}>
                                    Update password
                                </Button>
                                {passwordForm.recentlySuccessful && (
                                    <span className="inline-flex items-center gap-1 text-xs font-medium text-primary">
                                        <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
                                        Updated
                                    </span>
                                )}
                            </div>
                        </form>
                    </CardContent>
                </Card>

                {/* Two-Factor Authentication */}
                {canManageTwoFactor && (
                    <Card>
                        <CardHeader>
                            <div className="flex items-center justify-between gap-2">
                                <CardTitle className="flex items-center gap-2">
                                    <ShieldCheck className="h-4 w-4 text-primary" aria-hidden="true" />
                                    <span>Two-factor authentication</span>
                                </CardTitle>
                                <Badge variant={twoFactorEnabled ? 'success' : 'secondary'}>
                                    {twoFactorEnabled ? 'Enabled' : 'Disabled'}
                                </Badge>
                            </div>
                            <CardDescription>
                                Add an extra layer of protection with a time-based 6-digit code from an authenticator
                                app (Google Authenticator, 1Password, Authy, or Apple Passwords).
                            </CardDescription>
                        </CardHeader>

                        <CardContent className="space-y-4">
                            {twoFactorError && (
                                <Alert variant="destructive" onDismiss={() => setTwoFactorError(null)}>
                                    {twoFactorError}
                                </Alert>
                            )}
                            {twoFactorSuccess && (
                                <Alert variant="success" onDismiss={() => setTwoFactorSuccess(null)}>
                                    {twoFactorSuccess}
                                </Alert>
                            )}

                            {!twoFactorEnabled && !setupSecret && (
                                <Button type="button" onClick={handleEnableTwoFactor} loading={twoFactorLoading}>
                                    Enable two-factor authentication
                                </Button>
                            )}

                            {!twoFactorEnabled && setupSecret && (
                                <div className="space-y-4 rounded-lg border border-border bg-muted/30 p-4">
                                    <div className="space-y-2">
                                        <p className="text-sm font-medium text-foreground">
                                            1. Add this account to your authenticator app
                                        </p>
                                        <p className="text-xs text-muted-foreground">
                                            Enter the setup key below manually, or open it directly in your default
                                            authenticator app.
                                        </p>
                                        <div className="flex flex-wrap items-center gap-2 rounded-md border border-border bg-card px-3 py-2">
                                            <code className="flex-1 font-mono text-sm tracking-wider break-all text-foreground">
                                                {setupSecret}
                                            </code>
                                            <Button
                                                type="button"
                                                size="sm"
                                                variant="outline"
                                                leftIcon={
                                                    copiedField === 'secret' ? (
                                                        <Check className="h-3.5 w-3.5" />
                                                    ) : (
                                                        <Copy className="h-3.5 w-3.5" />
                                                    )
                                                }
                                                onClick={() => copyText(setupSecret, 'secret')}
                                            >
                                                {copiedField === 'secret' ? 'Copied' : 'Copy'}
                                            </Button>
                                        </div>
                                        {setupUri && (
                                            <a
                                                href={setupUri}
                                                className="inline-block text-xs font-medium text-primary hover:underline"
                                            >
                                                Open in authenticator app →
                                            </a>
                                        )}
                                    </div>

                                    <form
                                        onSubmit={handleConfirmTwoFactor}
                                        className="space-y-3 border-t border-border pt-4"
                                    >
                                        <Label htmlFor="totp_confirm_code" required>
                                            2. Enter the 6-digit code to confirm
                                        </Label>
                                        <div className="flex flex-col gap-2 sm:flex-row">
                                            <Input
                                                id="totp_confirm_code"
                                                name="code"
                                                type="text"
                                                inputMode="numeric"
                                                autoComplete="one-time-code"
                                                maxLength={6}
                                                placeholder="000000"
                                                required
                                                value={confirmCode}
                                                onChange={(e) => setConfirmCode(e.target.value)}
                                                className="font-mono tracking-widest tabular-money sm:max-w-44"
                                            />
                                            <Button type="submit" loading={twoFactorLoading}>
                                                Confirm &amp; activate
                                            </Button>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                onClick={() => {
                                                    setSetupSecret(null);
                                                    setSetupUri(null);
                                                    setConfirmCode('');
                                                }}
                                            >
                                                Cancel
                                            </Button>
                                        </div>
                                    </form>
                                </div>
                            )}

                            {twoFactorEnabled && (
                                <div className="space-y-4">
                                    <div className="flex flex-wrap items-center gap-2">
                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            loading={twoFactorLoading && !showRecoveryCodes}
                                            leftIcon={
                                                showRecoveryCodes ? (
                                                    <EyeOff className="h-3.5 w-3.5" />
                                                ) : (
                                                    <Eye className="h-3.5 w-3.5" />
                                                )
                                            }
                                            onClick={handleToggleRecoveryCodes}
                                        >
                                            {showRecoveryCodes ? 'Hide recovery codes' : 'View recovery codes'}
                                        </Button>

                                        <Button
                                            type="button"
                                            variant="outline"
                                            size="sm"
                                            loading={twoFactorLoading}
                                            leftIcon={<RefreshCw className="h-3.5 w-3.5" />}
                                            onClick={handleRegenerateRecoveryCodes}
                                        >
                                            Regenerate codes
                                        </Button>

                                        <Button
                                            type="button"
                                            variant="destructive"
                                            size="sm"
                                            onClick={() => setDisableTwoFactorOpen(true)}
                                        >
                                            Disable 2FA
                                        </Button>
                                    </div>

                                    {showRecoveryCodes && recoveryCodes && (
                                        <div className="space-y-3 rounded-lg border border-border bg-muted/30 p-4">
                                            <div className="flex items-center justify-between gap-2">
                                                <p className="text-xs font-medium text-foreground">
                                                    Emergency recovery codes (each can be used once)
                                                </p>
                                                <Button
                                                    type="button"
                                                    variant="ghost"
                                                    size="sm"
                                                    leftIcon={
                                                        copiedField === 'codes' ? (
                                                            <Check className="h-3.5 w-3.5" />
                                                        ) : (
                                                            <Copy className="h-3.5 w-3.5" />
                                                        )
                                                    }
                                                    onClick={() => copyText(recoveryCodes.join('\n'), 'codes')}
                                                >
                                                    {copiedField === 'codes' ? 'Copied' : 'Copy all'}
                                                </Button>
                                            </div>
                                            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                                                {recoveryCodes.map((code) => (
                                                    <code
                                                        key={code}
                                                        className="rounded border border-border bg-card px-2.5 py-1.5 text-center font-mono text-xs text-foreground"
                                                    >
                                                        {code}
                                                    </code>
                                                ))}
                                            </div>
                                        </div>
                                    )}
                                </div>
                            )}
                        </CardContent>
                    </Card>
                )}

                {/* Passkeys / WebAuthn */}
                {canManagePasskeys && (
                    <Card>
                        <CardHeader>
                            <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                                <div>
                                    <CardTitle className="flex items-center gap-2">
                                        <KeyRound className="h-4 w-4 text-primary" aria-hidden="true" />
                                        <span>Passkeys</span>
                                    </CardTitle>
                                    <CardDescription className="mt-1">
                                        Sign in faster and more securely using Touch ID, Face ID, Windows Hello, or a
                                        hardware security key.
                                    </CardDescription>
                                </div>
                                <Button
                                    type="button"
                                    size="sm"
                                    variant="outline"
                                    disabled={!passkeySupported}
                                    leftIcon={<Plus className="h-3.5 w-3.5" />}
                                    onClick={() => {
                                        setPasskeyError(null);
                                        setPasskeyName('');
                                        setAddPasskeyOpen(true);
                                    }}
                                >
                                    Add passkey
                                </Button>
                            </div>
                        </CardHeader>

                        <CardContent className="space-y-4">
                            {!passkeySupported && (
                                <Alert variant="info">Your browser does not currently support WebAuthn passkeys.</Alert>
                            )}
                            {passkeyError && (
                                <Alert variant="destructive" onDismiss={() => setPasskeyError(null)}>
                                    {passkeyError}
                                </Alert>
                            )}
                            {passkeySuccess && (
                                <Alert variant="success" onDismiss={() => setPasskeySuccess(null)}>
                                    {passkeySuccess}
                                </Alert>
                            )}

                            {passkeys.length === 0 ? (
                                <EmptyState
                                    icon={<KeyRound className="h-5 w-5" />}
                                    title="No passkeys registered"
                                    description="Register a passkey on this device for phishing-resistant passwordless sign-in."
                                />
                            ) : (
                                <div className="divide-y divide-border rounded-lg border border-border">
                                    {passkeys.map((pk) => (
                                        <div
                                            key={pk.id}
                                            className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between"
                                        >
                                            <div className="min-w-0">
                                                <div className="flex flex-wrap items-center gap-2">
                                                    <p className="truncate text-sm font-semibold text-foreground">
                                                        {pk.name}
                                                    </p>
                                                    <Badge variant="secondary">{pk.authenticator || 'Passkey'}</Badge>
                                                </div>
                                                <p className="mt-1 text-xs text-muted-foreground">
                                                    Added {formatDateTime(pk.created_at)}
                                                    {pk.last_used_at
                                                        ? ` · Last used ${formatDateTime(pk.last_used_at)}`
                                                        : ' · Never used'}
                                                </p>
                                            </div>
                                            <Button
                                                type="button"
                                                variant="ghost"
                                                size="sm"
                                                className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                                                leftIcon={<Trash2 className="h-3.5 w-3.5" />}
                                                onClick={() => setPasskeyToDelete(pk)}
                                            >
                                                Remove
                                            </Button>
                                        </div>
                                    ))}
                                </div>
                            )}
                        </CardContent>
                    </Card>
                )}
            </div>

            <ConfirmDialog
                open={disableTwoFactorOpen}
                onClose={() => setDisableTwoFactorOpen(false)}
                onConfirm={handleDisableTwoFactor}
                title="Disable two-factor authentication?"
                description="Your account will only be protected by your password and any registered passkeys."
                confirmLabel="Disable 2FA"
                destructive
                loading={twoFactorLoading}
            />

            <ConfirmDialog
                open={Boolean(passkeyToDelete)}
                onClose={() => setPasskeyToDelete(null)}
                onConfirm={handleDeletePasskey}
                title={`Remove passkey "${passkeyToDelete?.name ?? ''}"?`}
                description="You will no longer be able to sign in with this passkey."
                confirmLabel="Remove passkey"
                destructive
                loading={deletingPasskey}
            />

            <Dialog
                open={addPasskeyOpen}
                onClose={() => setAddPasskeyOpen(false)}
                title="Add a passkey"
                description="Name this device or security key, then follow your browser prompt to register it."
                size="sm"
            >
                <form onSubmit={handleRegisterPasskey} className="space-y-4">
                    <div>
                        <Label htmlFor="passkey_name" required>
                            Passkey name
                        </Label>
                        <Input
                            id="passkey_name"
                            name="name"
                            type="text"
                            placeholder="MacBook Touch ID"
                            autoFocus
                            required
                            maxLength={255}
                            value={passkeyName}
                            onChange={(e) => setPasskeyName(e.target.value)}
                            className="mt-1.5"
                        />
                    </div>
                    {passkeyError && <Alert variant="destructive">{passkeyError}</Alert>}
                    <DialogFooter className="-mx-6 -mb-5">
                        <Button
                            type="button"
                            variant="outline"
                            onClick={() => setAddPasskeyOpen(false)}
                            disabled={passkeyLoading}
                        >
                            Cancel
                        </Button>
                        <Button type="submit" loading={passkeyLoading}>
                            Continue to device prompt
                        </Button>
                    </DialogFooter>
                </form>
            </Dialog>
        </SettingsLayout>
    );
}
