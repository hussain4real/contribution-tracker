import { useForm } from '@inertiajs/react';
import { useState, type FormEvent } from 'react';
import { InputError } from '@/components/InputError';
import { Button, Input, Label } from '@/components/ui';
import { AuthLayout } from '@/layouts/AuthLayout';
import { routes } from '@/lib/routes';

export default function TwoFactorChallenge() {
    const [useRecovery, setUseRecovery] = useState(false);

    const { data, setData, post, processing, errors, clearErrors } = useForm({
        code: '',
        recovery_code: '',
    });

    const toggleMode = () => {
        setUseRecovery((prev) => !prev);
        setData({ code: '', recovery_code: '' });
        clearErrors();
    };

    const handleSubmit = (e: FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        post(routes.twoFactor.login());
    };

    return (
        <AuthLayout
            title="Two-factor authentication"
            heading={useRecovery ? 'Recovery code' : 'Authentication code'}
            description={
                useRecovery
                    ? 'Enter one of your saved emergency recovery codes to sign in.'
                    : 'Enter the 6-digit code from your authenticator app to finish signing in.'
            }
        >
            <form onSubmit={handleSubmit} className="space-y-4">
                {useRecovery ? (
                    <div>
                        <Label htmlFor="recovery_code" required>
                            Recovery code
                        </Label>
                        <Input
                            id="recovery_code"
                            name="recovery_code"
                            type="text"
                            autoComplete="one-time-code"
                            placeholder="xxxxx-xxxxx"
                            autoFocus
                            required
                            value={data.recovery_code}
                            onChange={(e) => setData('recovery_code', e.target.value)}
                            invalid={Boolean(errors.recovery_code)}
                            className="mt-1.5 font-mono"
                        />
                        <InputError message={errors.recovery_code} />
                    </div>
                ) : (
                    <div>
                        <Label htmlFor="code" required>
                            Authentication code
                        </Label>
                        <Input
                            id="code"
                            name="code"
                            type="text"
                            inputMode="numeric"
                            autoComplete="one-time-code"
                            placeholder="000000"
                            autoFocus
                            required
                            maxLength={16}
                            value={data.code}
                            onChange={(e) => setData('code', e.target.value)}
                            invalid={Boolean(errors.code)}
                            className="mt-1.5 text-center font-mono tracking-widest tabular-money"
                        />
                        <InputError message={errors.code} />
                    </div>
                )}

                <Button type="submit" className="w-full" loading={processing}>
                    Verify &amp; continue
                </Button>

                <div className="pt-1 text-center">
                    <button
                        type="button"
                        onClick={toggleMode}
                        className="cursor-pointer text-xs font-medium text-primary hover:underline"
                    >
                        {useRecovery ? 'Use an authentication code instead' : 'Use a recovery code instead'}
                    </button>
                </div>
            </form>
        </AuthLayout>
    );
}
