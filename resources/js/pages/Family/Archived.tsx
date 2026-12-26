import { router } from '@inertiajs/react';
import { Archive, Download, RotateCcw, ShieldAlert } from 'lucide-react';
import { useState } from 'react';
import {
    Alert,
    Button,
    buttonClasses,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    ConfirmDialog,
    PageHeader,
} from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatDateTime } from '@/lib/utils';

interface FamilyArchivedProps {
    family: {
        name: string;
        archived_at: string | null;
        purge_after: string | null;
        archive_reason: string | null;
        legal_hold: boolean;
    };
}

export default function FamilyArchived({ family: archivedFamily }: FamilyArchivedProps) {
    const { family, auth } = useAppProps();
    const slug = family?.slug ?? '';
    const isAdmin = auth.user?.role === 'admin';

    const [restoreOpen, setRestoreOpen] = useState(false);
    const [restoring, setRestoring] = useState(false);

    const handleRestore = () => {
        setRestoring(true);
        router.post(
            routes.family.settings.archiveRestore(slug),
            {},
            {
                onFinish: () => {
                    setRestoring(false);
                    setRestoreOpen(false);
                },
            },
        );
    };

    return (
        <AppLayout title="Family Archived">
            <PageHeader
                title={`${archivedFamily.name} is Archived`}
                description="Write operations are paused. Admins can export records or restore the family during the recovery window."
            />

            <div className="max-w-2xl space-y-6">
                {archivedFamily.legal_hold && (
                    <Alert
                        variant="destructive"
                        title={
                            <span className="inline-flex items-center gap-1.5">
                                <ShieldAlert className="h-4 w-4" aria-hidden="true" />
                                Legal hold active
                            </span>
                        }
                    >
                        This family workspace is under a compliance legal hold. Data purge is suspended until the hold
                        is lifted by the platform team.
                    </Alert>
                )}

                <Card>
                    <CardHeader>
                        <CardTitle className="flex items-center gap-2">
                            <Archive className="h-5 w-5 text-muted-foreground" aria-hidden="true" />
                            Archive Details
                        </CardTitle>
                        <CardDescription>
                            Full financial history remains preserved for export and recovery.
                        </CardDescription>
                    </CardHeader>
                    <CardContent className="space-y-4">
                        <dl className="grid gap-4 sm:grid-cols-2">
                            <div className="rounded-md border border-border/70 bg-muted/30 p-3.5">
                                <dt className="text-xs font-medium text-muted-foreground">Archived at</dt>
                                <dd className="mt-1 text-sm font-semibold">
                                    {formatDateTime(archivedFamily.archived_at)}
                                </dd>
                            </div>
                            <div className="rounded-md border border-border/70 bg-muted/30 p-3.5">
                                <dt className="text-xs font-medium text-muted-foreground">Scheduled purge after</dt>
                                <dd className="mt-1 text-sm font-semibold">
                                    {archivedFamily.legal_hold
                                        ? 'Suspended (legal hold)'
                                        : formatDateTime(archivedFamily.purge_after)}
                                </dd>
                            </div>
                        </dl>

                        {archivedFamily.archive_reason && (
                            <div>
                                <p className="text-xs font-medium text-muted-foreground">Reason</p>
                                <p className="mt-1 text-sm text-foreground">{archivedFamily.archive_reason}</p>
                            </div>
                        )}

                        {isAdmin && (
                            <div className="flex flex-wrap gap-3 pt-2">
                                <a
                                    href={routes.family.settings.archiveExport(slug)}
                                    className={buttonClasses({ variant: 'outline' })}
                                >
                                    <Download className="h-4 w-4" aria-hidden="true" />
                                    Export JSON archive
                                </a>
                                <Button
                                    leftIcon={<RotateCcw className="h-4 w-4" aria-hidden="true" />}
                                    onClick={() => setRestoreOpen(true)}
                                >
                                    Restore family
                                </Button>
                            </div>
                        )}
                    </CardContent>
                </Card>
            </div>

            <ConfirmDialog
                open={restoreOpen}
                onClose={() => setRestoreOpen(false)}
                onConfirm={handleRestore}
                title={`Restore ${archivedFamily.name}?`}
                description="Your family dashboard, contributions, and member access will become active again immediately."
                confirmLabel="Restore workspace"
                loading={restoring}
            />
        </AppLayout>
    );
}
