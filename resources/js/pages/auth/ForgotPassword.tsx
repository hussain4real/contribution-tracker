import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Alert, Button, Input, Label } from '@/components/ui';
import { AuthLayout } from '@/layouts/AuthLayout';
import { routes } from '@/lib/routes';

interface ForgotPasswordProps {
    status?: string | null;
}

export default function ForgotPassword({ status }: ForgotPasswordProps) {
    const { data, setData, post, processing, errors } = useForm({
        email: '',
    });

    const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        post(routes.password.email());
    };

    return (
        <AuthLayout
            title="Forgot password"
            heading="Forgot your password?"
            description="Enter your email address and we'll send you a link to choose a new password."
            footer={
                <>
                    Remembered it?{' '}
                    <Link href={routes.login()} className="font-medium text-primary hover:underline">
                        Return to log in
                    </Link>
                </>
            }
        >
            {status && (
                <Alert variant="success" className="mb-4">
                    {status}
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
                        autoComplete="email"
                        autoFocus
                        required
                        value={data.email}
                        onChange={(e) => setData('email', e.target.value)}
                        invalid={Boolean(errors.email)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.email} />
                </div>

                <Button type="submit" className="w-full" loading={processing}>
                    Send password reset link
                </Button>
            </form>
        </AuthLayout>
    );
}
