import { useForm } from '@inertiajs/react';
import type { FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Button, Input, Label } from '@/components/ui';
import { AuthLayout } from '@/layouts/AuthLayout';
import { routes } from '@/lib/routes';

export default function ConfirmPassword() {
    const { data, setData, post, processing, errors, reset } = useForm({
        password: '',
    });

    const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        post(routes.password.confirm(), {
            onFinish: () => reset('password'),
        });
    };

    return (
        <AuthLayout
            title="Confirm password"
            heading="Confirm your password"
            description="This is a secure area of FamilyFund. Please confirm your password before continuing."
        >
            <form onSubmit={handleSubmit} className="space-y-4">
                <div>
                    <Label htmlFor="password" required>
                        Password
                    </Label>
                    <Input
                        id="password"
                        name="password"
                        type="password"
                        autoComplete="current-password"
                        autoFocus
                        required
                        value={data.password}
                        onChange={(e) => setData('password', e.target.value)}
                        invalid={Boolean(errors.password)}
                        className="mt-1.5"
                    />
                    <InputError message={errors.password} />
                </div>

                <Button type="submit" className="w-full" loading={processing}>
                    Confirm password
                </Button>
            </form>
        </AuthLayout>
    );
}
