import { Check, Monitor, Moon, Sun } from 'lucide-react';
import { ThemeToggle } from '@/components/ThemeToggle';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui';
import { useTheme } from '@/hooks/useTheme';
import { SettingsLayout } from '@/layouts/SettingsLayout';
import { cn } from '@/lib/utils';
import type { ThemeMode } from '@/types';

const OPTIONS: {
    value: ThemeMode;
    title: string;
    description: string;
    icon: typeof Sun;
    previewBg: string;
    previewCard: string;
    previewLine: string;
    previewAccent: string;
}[] = [
    {
        value: 'light',
        title: 'Light',
        description: 'Warm off-white ledger surface designed for bright rooms and daytime clarity.',
        icon: Sun,
        previewBg: 'bg-[#f8f8f6]',
        previewCard: 'bg-white border-[#e4e4df]',
        previewLine: 'bg-[#d6d6cf]',
        previewAccent: 'bg-[#047857]',
    },
    {
        value: 'dark',
        title: 'Dark',
        description: 'Calm low-glare dark canvas with emerald highlights for comfortable evening review.',
        icon: Moon,
        previewBg: 'bg-[#111312]',
        previewCard: 'bg-[#181b19] border-[#2b302c]',
        previewLine: 'bg-[#363c38]',
        previewAccent: 'bg-[#34d399]',
    },
    {
        value: 'system',
        title: 'System',
        description: 'Automatically matches your device appearance whenever it switches between light and dark.',
        icon: Monitor,
        previewBg: 'bg-gradient-to-br from-[#f8f8f6] from-50% to-[#111312] to-50%',
        previewCard: 'bg-white/90 border-[#d6d6cf]',
        previewLine: 'bg-[#a1a8a3]',
        previewAccent: 'bg-[#047857]',
    },
];

export default function Appearance() {
    const { theme, resolvedTheme, setTheme } = useTheme();

    return (
        <SettingsLayout
            title="Appearance"
            activeTab="appearance"
            description="Choose how FamilyFund looks on this device. Your preference is saved locally."
        >
            <Card>
                <CardHeader>
                    <CardTitle as="h2">Color theme</CardTitle>
                    <CardDescription>
                        Currently displaying in <span className="font-medium text-foreground">{resolvedTheme}</span>{' '}
                        mode.
                    </CardDescription>
                </CardHeader>

                <CardContent className="space-y-6">
                    <div>
                        <ThemeToggle variant="segmented" />
                    </div>

                    <div className="grid gap-4 sm:grid-cols-3">
                        {OPTIONS.map((option) => {
                            const Icon = option.icon;
                            const selected = theme === option.value;
                            return (
                                <button
                                    key={option.value}
                                    type="button"
                                    onClick={() => setTheme(option.value)}
                                    aria-pressed={selected}
                                    className={cn(
                                        'group flex cursor-pointer flex-col rounded-xl border p-3 text-left transition-colors',
                                        'focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none',
                                        selected
                                            ? 'border-primary bg-accent/40 ring-1 ring-primary/25'
                                            : 'border-border bg-card hover:border-primary/40',
                                    )}
                                >
                                    <div
                                        className={cn(
                                            'mb-3 flex h-20 w-full items-center justify-center rounded-lg border border-border/60 p-2.5',
                                            option.previewBg,
                                        )}
                                    >
                                        <div
                                            className={cn(
                                                'flex h-full w-full flex-col justify-between rounded-md border p-2 shadow-xs',
                                                option.previewCard,
                                            )}
                                        >
                                            <div className="flex items-center gap-1.5">
                                                <span className={cn('h-2 w-2 rounded-full', option.previewAccent)} />
                                                <span className={cn('h-1.5 w-12 rounded-full', option.previewLine)} />
                                            </div>
                                            <div className="space-y-1">
                                                <span
                                                    className={cn(
                                                        'block h-1.5 w-full rounded-full',
                                                        option.previewLine,
                                                    )}
                                                />
                                                <span
                                                    className={cn('block h-1.5 w-2/3 rounded-full', option.previewLine)}
                                                />
                                            </div>
                                        </div>
                                    </div>

                                    <div className="flex items-center justify-between gap-2">
                                        <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-foreground">
                                            <Icon className="h-3.5 w-3.5 text-muted-foreground" aria-hidden="true" />
                                            <span>{option.title}</span>
                                        </span>
                                        {selected && (
                                            <span className="flex h-5 w-5 items-center justify-center rounded-full bg-primary text-primary-foreground">
                                                <Check className="h-3 w-3" aria-hidden="true" />
                                            </span>
                                        )}
                                    </div>
                                    <p className="mt-1.5 text-xs leading-relaxed text-muted-foreground">
                                        {option.description}
                                    </p>
                                </button>
                            );
                        })}
                    </div>
                </CardContent>
            </Card>
        </SettingsLayout>
    );
}
