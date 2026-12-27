import { router, useForm } from '@inertiajs/react';
import { LogOut, MailCheck } from 'lucide-react';
import type { FormEvent } from 'react';
import { Alert, Button } from '@/components/ui';
import { AuthLayout } from '@/layouts/AuthLayout';
import { routes } from '@/lib/routes';

interface VerifyEmailProps {
    status?: string | null;
}

export default function VerifyEmail({ status }: VerifyEmailProps) {
    const { post, processing } = useForm({});

    const handleResend = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        post(routes.verification.send());
    };

    const handleLogout = () => {
        router.post(routes.logout());
    };

    const linkSent = status === 'verification-link-sent';

    return (
        <AuthLayout
            title="Verify email"
            heading="Verify your email address"
            description="Check your inbox and click the verification link we sent to activate your account."
        >
            <div className="space-y-4">
                <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-accent text-accent-foreground">
                    <MailCheck className="h-6 w-6" aria-hidden="true" />
                </div>

                {linkSent ? (
                    <Alert variant="success">
                        A fresh verification link has been sent to the email address you registered with.
                    </Alert>
                ) : status ? (
                    <Alert variant="info">{status}</Alert>
                ) : null}

                <form onSubmit={handleResend}>
                    <Button type="submit" className="w-full" loading={processing}>
                        Resend verification email
                    </Button>
                </form>

                <Button
                    type="button"
                    variant="ghost"
                    className="w-full"
                    leftIcon={<LogOut className="h-4 w-4" />}
                    onClick={handleLogout}
                >
                    Log out
                </Button>
            </div>
        </AuthLayout>
    );
}
