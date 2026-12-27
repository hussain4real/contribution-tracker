import { router } from '@inertiajs/react';
import { CheckCheck, ExternalLink, History, Tag } from 'lucide-react';
import { useState } from 'react';
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, EmptyState, PageHeader } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import { routes } from '@/lib/routes';
import { formatDate } from '@/lib/utils';

interface Release {
    id: number;
    name: string;
    tag_name: string;
    body: string;
    html_url: string;
    published_at: string;
    prerelease: boolean;
}

interface ChangelogIndexProps {
    releases?: Release[];
}

function unescapeServerEntities(text: string): string {
    return text
        .replace(/&lt;/g, '<')
        .replace(/&gt;/g, '>')
        .replace(/&quot;/g, '"')
        .replace(/&#34;/g, '"')
        .replace(/&#39;/g, "'")
        .replace(/&amp;/g, '&');
}

function ReleaseBody({ body }: { body: string }) {
    const decoded = unescapeServerEntities(body).trim();
    if (!decoded) {
        return <p className="text-sm text-muted-foreground">No release notes provided for this version.</p>;
    }

    const lines = decoded.split(/\r?\n/);

    return (
        <div className="space-y-1.5 text-sm leading-relaxed text-muted-foreground">
            {lines.map((rawLine, index) => {
                const line = rawLine.trim();
                if (!line) return <div key={index} className="h-1.5" />;

                if (line.startsWith('### ')) {
                    return (
                        <h4 key={index} className="pt-2 text-sm font-semibold text-foreground">
                            {line.slice(4)}
                        </h4>
                    );
                }
                if (line.startsWith('## ')) {
                    return (
                        <h3 key={index} className="pt-2 text-base font-semibold text-foreground">
                            {line.slice(3)}
                        </h3>
                    );
                }
                if (line.startsWith('- ') || line.startsWith('* ')) {
                    return (
                        <div key={index} className="flex items-start gap-2 pl-1">
                            <span className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-primary/70" aria-hidden="true" />
                            <span>{line.slice(2)}</span>
                        </div>
                    );
                }

                return <p key={index}>{line}</p>;
            })}
        </div>
    );
}

export default function ChangelogIndex({ releases = [] }: ChangelogIndexProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';
    const [markingSeen, setMarkingSeen] = useState(false);

    const handleMarkSeen = () => {
        if (!slug) return;
        setMarkingSeen(true);
        router.post(
            routes.family.changelogSeen(slug),
            {},
            {
                preserveScroll: true,
                onFinish: () => setMarkingSeen(false),
            },
        );
    };

    return (
        <AppLayout title="Changelog">
            <div className="max-w-3xl space-y-6">
                <PageHeader
                    title="Changelog"
                    description="Recent improvements, bug fixes, and new features added to FamilyFund."
                    actions={
                        slug && releases.length > 0 ? (
                            <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                loading={markingSeen}
                                leftIcon={<CheckCheck className="h-3.5 w-3.5" />}
                                onClick={handleMarkSeen}
                            >
                                Mark all seen
                            </Button>
                        ) : undefined
                    }
                />

                {releases.length === 0 ? (
                    <Card>
                        <CardContent>
                            <EmptyState
                                icon={<History className="h-5 w-5" />}
                                title="No release notes available"
                                description="Product updates will appear here whenever a new release is published."
                            />
                        </CardContent>
                    </Card>
                ) : (
                    <div className="space-y-4">
                        {releases.map((release, idx) => (
                            <Card key={release.id}>
                                <CardHeader>
                                    <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
                                        <div className="space-y-1">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <CardTitle>{release.name || release.tag_name}</CardTitle>
                                                <Badge variant="outline" icon={<Tag className="h-3 w-3" />}>
                                                    {release.tag_name}
                                                </Badge>
                                                {idx === 0 && <Badge variant="success">Latest</Badge>}
                                                {release.prerelease && <Badge variant="warning">Prerelease</Badge>}
                                            </div>
                                            <p className="text-xs text-muted-foreground">
                                                Published {formatDate(release.published_at)}
                                            </p>
                                        </div>

                                        {release.html_url && (
                                            <a
                                                href={release.html_url}
                                                target="_blank"
                                                rel="noopener noreferrer"
                                                className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                                            >
                                                <span>View release</span>
                                                <ExternalLink className="h-3 w-3" aria-hidden="true" />
                                            </a>
                                        )}
                                    </div>
                                </CardHeader>
                                <CardContent>
                                    <ReleaseBody body={release.body} />
                                </CardContent>
                            </Card>
                        ))}
                    </div>
                )}
            </div>
        </AppLayout>
    );
}
