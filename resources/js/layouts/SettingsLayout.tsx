import type { ReactNode } from 'react';
import { AppLayout } from './AppLayout';
import { PageHeader } from '@/components/ui/PageHeader';
import { Tabs, type TabItem } from '@/components/ui/Tabs';
import { routes } from '@/lib/routes';

export type SettingsTab = 'profile' | 'security' | 'appearance';

export interface SettingsLayoutProps {
    title?: string;
    activeTab: SettingsTab;
    description?: string;
    children: ReactNode;
}

const SETTINGS_TABS: TabItem[] = [
    { id: 'profile', label: 'Profile', href: routes.settings.profile.edit() },
    { id: 'security', label: 'Security', href: routes.settings.security.edit() },
    { id: 'appearance', label: 'Appearance', href: routes.settings.appearance.edit() },
];

export function SettingsLayout({
    title = 'Account Settings',
    activeTab,
    description = 'Manage your personal profile, security controls, and display preferences.',
    children,
}: SettingsLayoutProps) {
    return (
        <AppLayout title={title}>
            <div className="max-w-3xl space-y-6">
                <PageHeader title="Account Settings" description={description} className="pb-2" />
                <Tabs tabs={SETTINGS_TABS} activeId={activeTab} ariaLabel="Account settings sections" />
                <div className="pt-1">{children}</div>
            </div>
        </AppLayout>
    );
}
