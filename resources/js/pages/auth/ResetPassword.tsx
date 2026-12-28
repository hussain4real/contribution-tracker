import { Link, useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Button, Input, Label } from '@/components/ui';
import { AuthLayout } from '@/layouts/AuthLayout';
import { routes } from '@/lib/routes';

interface ResetPasswordProps {
    token: string;
    email: string;
}

export default function ResetPassword({ token, email }: ResetPasswordProps) {
    const { data, setData, post, processing, errors, reset } = useForm({
        token,
        email: email ?? '',
        password: '',
        password_confirmation: '',
    });

    const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        post(routes.password.update(), {
            onFinish: () => reset('password', 'password_confirmation'),
        });
    };

    return (
        <AuthLayout
            title="Reset password"
            heading="Reset your password"
            description="Choose a new password for your FamilyFund account."
            footer={
                <Link href={routes.login()} className="font-medium text-primary hover:underline">
                    Return to log in
                </Link>
            }
        >
            <form onSubmit={handleSubmit} className="space-y-4">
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
                        value={data.email}
                        onChange={(e) => setData('email', e.target.value)}
                        invalid={Boolean(errors.email)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.email} />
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
                        autoFocus
                        required
                        minLength={8}
                        value={data.password}
                        onChange={(e) => setData('password', e.target.value)}
                        invalid={Boolean(errors.password)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.password} />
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
                        value={data.password_confirmation}
                        onChange={(e) => setData('password_confirmation', e.target.value)}
                        invalid={Boolean(errors.password_confirmation)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.password_confirmation} />
                </div>

                <Button type="submit" className="w-full" loading={processing}>
                    Reset password
                </Button>
            </form>
        </AuthLayout>
    );
}
