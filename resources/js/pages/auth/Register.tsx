import { Link, router, useForm, usePage } from '@inertiajs/react';
import { useMemo, useRef, useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { PublicAnalytics } from '@/components/PublicAnalytics';
import { Alert, Button, Input, Label } from '@/components/ui';
import { AuthLayout } from '@/layouts/AuthLayout';
import { recordSignup } from '@/lib/publicAnalytics';
import { routes } from '@/lib/routes';

export default function Register() {
    const { url } = usePage();

    const query = useMemo(() => {
        const idx = url.indexOf('?');
        return new URLSearchParams(idx >= 0 ? url.slice(idx + 1) : '');
    }, [url]);

    const initialInvitationToken = query.get('invitation_token') ?? query.get('invitation') ?? '';
    const initialEmail = query.get('email') ?? '';
    const hasInvitation = initialInvitationToken.trim().length > 0;

    const { data, setData, post, processing, errors, reset } = useForm({
        name: '',
        email: initialEmail,
        password: '',
        password_confirmation: '',
        family_name: '',
        invitation_token: initialInvitationToken,
    });

    const pending = useRef(false);
    const [completing, setCompleting] = useState(false);
    const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        if (pending.current || completing) return;
        pending.current = true;
        const stop = router.on('location', ({ detail }) => {
            if (
                hasInvitation ||
                detail.versionChange ||
                detail.url.href !== window.location.origin + routes.registrationComplete()
            ) {
                return;
            }
            setCompleting(true);
            // Back must not restore a completed form with the new member's details.
            void recordSignup().finally(() => window.location.replace(detail.url.href));
            return false;
        });
        post(routes.register(), {
            onFinish: () => {
                stop();
                pending.current = false;
                reset('password', 'password_confirmation');
            },
        });
    };

    return (
        <AuthLayout
            notice={<PublicAnalytics />}
            title={hasInvitation ? 'Join family' : 'Create account'}
            heading={hasInvitation ? 'Create your account to join' : 'Start your family fund'}
            description={
                hasInvitation
                    ? 'Complete your details below to accept your invitation.'
                    : 'Every new family includes a 6-month free trial of the Family plan.'
            }
            footer={
                <>
                    Already have an account?{' '}
                    <Link href={routes.login()} className="font-medium text-primary hover:underline">
                        Log in
                    </Link>
                </>
            }
        >
            {(errors.invitation_token || (errors as Record<string, string | undefined>).invitation) && (
                <Alert variant="destructive" className="mb-4">
                    {errors.invitation_token || (errors as Record<string, string | undefined>).invitation}
                </Alert>
            )}

            <form onSubmit={handleSubmit} className="space-y-4">
                <div>
                    <Label htmlFor="name" required>
                        Full name
                    </Label>
                    <Input
                        id="name"
                        name="name"
                        type="text"
                        placeholder="Adaeze Okafor"
                        autoComplete="name"
                        autoFocus
                        required
                        value={data.name}
                        onChange={(e) => setData('name', e.target.value)}
                        invalid={Boolean(errors.name)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.name} />
                </div>

                <div>
                    <Label htmlFor="email" required>
                        Email address
                    </Label>
                    <Input
                        id="email"
                        name="email"
                        type="email"
                        placeholder="you@example.com"
                        autoComplete="email"
                        required
                        value={data.email}
                        onChange={(e) => setData('email', e.target.value)}
                        invalid={Boolean(errors.email)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.email} />
                </div>

                {!hasInvitation && (
                    <div>
                        <Label htmlFor="family_name" required>
                            Family or group name
                        </Label>
                        <Input
                            id="family_name"
                            name="family_name"
                            type="text"
                            placeholder="Okafor Family Fund"
                            required
                            value={data.family_name}
                            onChange={(e) => setData('family_name', e.target.value)}
                            invalid={Boolean(errors.family_name)}
                            className="mt-1.5"
                        />
                        <InputError message={errors.family_name} />
                    </div>
                )}

                <div>
                    <Label htmlFor="password" required>
                        Password
                    </Label>
                    <Input
                        id="password"
                        name="password"
                        type="password"
                        autoComplete="new-password"
                        required
                        minLength={8}
                        value={data.password}
                        onChange={(e) => setData('password', e.target.value)}
                        invalid={Boolean(errors.password)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.password} />
                    <p className="mt-1 text-xs text-muted-foreground">Must be at least 8 characters.</p>
                </div>

                <div>
                    <Label htmlFor="password_confirmation" required>
                        Confirm password
                    </Label>
                    <Input
                        id="password_confirmation"
                        name="password_confirmation"
                        type="password"
                        autoComplete="new-password"
                        required
                        minLength={8}
                        value={data.password_confirmation}
                        onChange={(e) => setData('password_confirmation', e.target.value)}
                        invalid={Boolean(errors.password_confirmation)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.password_confirmation} />
                </div>

                <Button type="submit" className="w-full" loading={processing || completing}>
                    {hasInvitation ? 'Create account & join' : 'Create account'}
                </Button>

                <p className="text-center text-xs leading-relaxed text-muted-foreground">
                    By continuing, you agree to our{' '}
                    <Link href={routes.terms()} className="underline hover:text-foreground">
                        Terms
                    </Link>{' '}
                    and{' '}
                    <Link href={routes.privacy()} className="underline hover:text-foreground">
                        Privacy Policy
                    </Link>
                    .
                </p>
            </form>
        </AuthLayout>
    );
}
