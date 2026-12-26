import { Link, useForm } from '@inertiajs/react';
import { KeyRound } from 'lucide-react';
import { useEffect, useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Alert, Button, Checkbox, Input, Label } from '@/components/ui';
import { AuthLayout } from '@/layouts/AuthLayout';
import { routes } from '@/lib/routes';

interface LoginProps {
    canResetPassword?: boolean;
    canRegister?: boolean;
    status?: string | null;
}

interface PasskeyAllowCredential {
    type: PublicKeyCredentialType;
    id: string;
}

interface PasskeyLoginOptionsResponse {
    challenge: string;
    rpId?: string;
    timeout?: number;
    userVerification?: UserVerificationRequirement;
    allowCredentials?: PasskeyAllowCredential[];
}

function getXsrfToken(): string | null {
    if (typeof document === 'undefined') return null;
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : null;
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
        // Non-JSON response; use fallback
    }
    return fallback;
}

export default function Login({ canResetPassword = true, canRegister = true, status }: LoginProps) {
    const { data, setData, post, processing, errors, reset } = useForm({
        email: '',
        password: '',
        remember: false,
    });

    const [passkeySupported, setPasskeySupported] = useState(false);
    const [passkeyLoading, setPasskeyLoading] = useState(false);
    const [passkeyError, setPasskeyError] = useState<string | null>(null);

    useEffect(() => {
        setPasskeySupported(
            typeof window !== 'undefined' && Boolean(window.PublicKeyCredential && navigator.credentials),
        );
    }, []);

    const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        setPasskeyError(null);
        post(routes.login(), {
            onFinish: () => reset('password'),
        });
    };

    const handlePasskeyLogin = async () => {
        setPasskeyError(null);
        setPasskeyLoading(true);

        try {
            const xsrf = getXsrfToken();
            const headers: Record<string, string> = {
                Accept: 'application/json',
                'Content-Type': 'application/json',
                'X-Requested-With': 'XMLHttpRequest',
            };
            if (xsrf) headers['X-XSRF-TOKEN'] = xsrf;

            const optionsRes = await fetch(routes.passkeys.loginOptions(), {
                method: 'POST',
                credentials: 'same-origin',
                headers,
                body: JSON.stringify({ email: data.email.trim() }),
            });

            if (!optionsRes.ok) {
                throw new Error(await extractErrorMessage(optionsRes, 'Could not start passkey sign-in.'));
            }

            const options = (await optionsRes.json()) as PasskeyLoginOptionsResponse;

            const publicKey: PublicKeyCredentialRequestOptions = {
                challenge: base64UrlToBuffer(options.challenge),
                rpId: options.rpId,
                timeout: options.timeout,
                userVerification: options.userVerification,
                allowCredentials: options.allowCredentials?.map((cred) => ({
                    type: cred.type,
                    id: base64UrlToBuffer(cred.id),
                })),
            };

            const assertion = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null;
            if (!assertion) {
                throw new Error('Passkey sign-in was cancelled.');
            }

            const response = assertion.response as AuthenticatorAssertionResponse;
            const credentialPayload = {
                id: assertion.id,
                rawId: bufferToBase64Url(assertion.rawId),
                type: assertion.type,
                response: {
                    clientDataJSON: bufferToBase64Url(response.clientDataJSON),
                    authenticatorData: bufferToBase64Url(response.authenticatorData),
                    signature: bufferToBase64Url(response.signature),
                    userHandle: response.userHandle ? bufferToBase64Url(response.userHandle) : '',
                },
            };

            const loginRes = await fetch(routes.passkeys.login(), {
                method: 'POST',
                credentials: 'same-origin',
                headers,
                body: JSON.stringify({
                    credential: credentialPayload,
                    remember: data.remember,
                }),
            });

            if (!loginRes.ok) {
                throw new Error(await extractErrorMessage(loginRes, 'We could not verify that passkey.'));
            }

            const result = (await loginRes.json()) as { redirect?: string };
            window.location.assign(result.redirect || routes.legacyDashboard());
        } catch (err) {
            if (err instanceof DOMException && err.name === 'NotAllowedError') {
                setPasskeyError('Passkey sign-in was cancelled or timed out.');
            } else if (err instanceof Error) {
                setPasskeyError(err.message);
            } else {
                setPasskeyError('Unable to sign in with a passkey right now.');
            }
        } finally {
            setPasskeyLoading(false);
        }
    };

    return (
        <AuthLayout
            title="Log in"
            heading="Welcome back"
            description="Sign in to access your family contribution ledger."
            footer={
                canRegister ? (
                    <>
                        Don&apos;t have an account?{' '}
                        <Link href={routes.register()} className="font-medium text-primary hover:underline">
                            Create a family fund
                        </Link>
                    </>
                ) : null
            }
        >
            {status && (
                <Alert variant="success" className="mb-4">
                    {status}
                </Alert>
            )}

            {passkeyError && (
                <Alert variant="destructive" className="mb-4" onDismiss={() => setPasskeyError(null)}>
                    {passkeyError}
                </Alert>
            )}

            <form onSubmit={handleSubmit} className="space-y-4">
                <div>
                    <Label htmlFor="email" required>
                        Email address
                    </Label>
                    <Input
                        id="email"
                        name="email"
                        type="email"
                        placeholder="you@example.com"
                        autoComplete="email webauthn"
                        autoFocus
                        required
                        value={data.email}
                        onChange={(e) => setData('email', e.target.value)}
                        invalid={Boolean(errors.email)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.email} />
                </div>

                <div>
                    <div className="flex items-center justify-between gap-2">
                        <Label htmlFor="password" required>
                            Password
                        </Label>
                        {canResetPassword && (
                            <Link
                                href={routes.password.request()}
                                className="text-xs font-medium text-primary hover:underline"
                            >
                                Forgot password?
                            </Link>
                        )}
                    </div>
                    <Input
                        id="password"
                        name="password"
                        type="password"
                        autoComplete="current-password"
                        required
                        value={data.password}
                        onChange={(e) => setData('password', e.target.value)}
                        invalid={Boolean(errors.password)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.password} />
                </div>

                <Checkbox
                    id="remember"
                    name="remember"
                    checked={data.remember}
                    onChange={(e) => setData('remember', e.target.checked)}
                    label="Keep me signed in"
                />

                <Button type="submit" className="w-full" loading={processing} disabled={passkeyLoading}>
                    Log in
                </Button>
            </form>

            {passkeySupported && (
                <div className="mt-5">
                    <div className="relative flex items-center justify-center">
                        <span className="w-full border-t border-border" />
                        <span className="absolute bg-card px-2.5 text-xs text-muted-foreground">or</span>
                    </div>

                    <Button
                        type="button"
                        variant="outline"
                        className="mt-5 w-full"
                        loading={passkeyLoading}
                        disabled={processing}
                        leftIcon={<KeyRound className="h-4 w-4" />}
                        onClick={handlePasskeyLogin}
                    >
                        Sign in with Passkey
                    </Button>
                </div>
            )}
        </AuthLayout>
    );
}
