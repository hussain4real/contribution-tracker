import { Link, router } from '@inertiajs/react';
import { ArrowLeft, Check, Edit2, MessageSquarePlus, Search, Sparkles, Trash2, X } from 'lucide-react';
import { memo, useLayoutEffect, useRef, useState } from 'react';
import { ConfirmDialog, Input } from '@/components/ui';
import { routes } from '@/lib/routes';
import { cn, formatRelativeTime } from '@/lib/utils';

export interface ConversationSummary {
    id: string;
    title: string;
    updated_at: string;
    read_only?: boolean;
}

export interface QuotaStatus {
    limit: number | null;
    used: number;
    remaining: number | null;
    exhausted: boolean;
    error?: string;
}

interface ChatHistoryProps {
    slug: string;
    conversations: ConversationSummary[];
    activeId: string | null;
    quota: QuotaStatus;
    mobileOpen: boolean;
    onBack: () => void;
}

export function NewChatLink({ slug }: { slug: string }) {
    return (
        <Link
            href={routes.family.ai.index(slug)}
            aria-label="New chat"
            className="inline-flex h-10 shrink-0 items-center justify-center gap-1.5 rounded-md bg-primary px-3 text-sm font-medium text-primary-foreground transition-colors hover:bg-primary/90 lg:h-9 lg:px-2.5"
        >
            <MessageSquarePlus className="size-4" aria-hidden="true" />
            New
        </Link>
    );
}

function chatTitle(conversation: ConversationSummary) {
    return conversation.title || 'Untitled chat';
}

export const ChatHistory = memo(function ChatHistory({
    slug,
    conversations,
    activeId,
    quota,
    mobileOpen,
    onBack,
}: ChatHistoryProps) {
    const [search, setSearch] = useState('');
    const [renamingId, setRenamingId] = useState<string | null>(null);
    const [renameTitle, setRenameTitle] = useState('');
    const [deleting, setDeleting] = useState<ConversationSummary | null>(null);
    const backButton = useRef<HTMLButtonElement>(null);
    const list = useRef<HTMLDivElement>(null);
    const selected = useRef<HTMLDivElement>(null);
    const query = search.trim().toLowerCase();
    const matches = conversations.filter((chat) => chatTitle(chat).toLowerCase().includes(query));
    const quotaPct = quota.limit ? Math.min(100, (quota.used / quota.limit) * 100) : 0;

    useLayoutEffect(() => {
        if (mobileOpen) backButton.current?.focus({ preventScroll: true });
    }, [mobileOpen]);

    useLayoutEffect(() => {
        const panel = list.current;
        if (!panel) return;
        const current = selected.current;
        panel.scrollTop = !query && current ? current.offsetTop - (panel.clientHeight - current.offsetHeight) / 2 : 0;
    }, [activeId, mobileOpen, query]);

    const back = () => {
        setRenamingId(null);
        setSearch('');
        onBack();
    };

    const saveRename = (id: string) => {
        const title = renameTitle.trim();
        if (!title) return;
        router.patch(
            routes.family.ai.conversationRename(slug, id),
            { title },
            {
                preserveScroll: true,
                onSuccess: () => {
                    setRenamingId(null);
                    setSearch('');
                },
            },
        );
    };

    return (
        <>
            <aside
                id="chat-history"
                aria-label="Conversations"
                className={cn(
                    'min-h-0 w-full shrink-0 flex-col bg-card md:rounded-lg md:border md:border-border lg:flex lg:w-72',
                    mobileOpen ? 'flex' : 'hidden',
                )}
                onKeyDown={(event) => {
                    if (event.key !== 'Escape' || deleting) return;
                    if (renamingId) setRenamingId(null);
                    else if (search) setSearch('');
                    else if (mobileOpen) back();
                }}
            >
                <div className="flex shrink-0 items-center justify-between gap-2 px-3 py-2">
                    <button
                        ref={backButton}
                        type="button"
                        onClick={back}
                        className="flex h-10 items-center gap-2 rounded-md px-1 text-sm font-semibold lg:hidden"
                    >
                        <ArrowLeft className="size-4" aria-hidden="true" />
                        Back to chat
                    </button>
                    <div className="hidden items-center gap-2 text-sm font-semibold lg:flex">
                        <Sparkles className="size-4 text-primary" aria-hidden="true" />
                        Conversations
                    </div>
                    <NewChatLink slug={slug} />
                </div>
                {conversations.length > 0 && (
                    <div className="relative shrink-0 border-b border-border px-3 pb-3">
                        <Search
                            className="pointer-events-none absolute top-3 left-6 size-4 text-muted-foreground"
                            aria-hidden="true"
                        />
                        <Input
                            type="search"
                            aria-label="Search chats"
                            placeholder="Search chats"
                            className="pl-9"
                            value={search}
                            onChange={(event) => {
                                setRenamingId(null);
                                setSearch(event.target.value);
                            }}
                        />
                    </div>
                )}
                <div ref={list} className="relative min-h-0 flex-1 space-y-1 overflow-y-auto overscroll-contain p-2">
                    {matches.length === 0 && (
                        <p role="status" className="px-2 py-6 text-center text-sm text-muted-foreground">
                            {conversations.length ? 'No matching chats.' : 'No saved conversations yet.'}
                        </p>
                    )}
                    {matches.map((chat) => {
                        const active = chat.id === activeId;
                        const title = chatTitle(chat);
                        return (
                            <div
                                key={chat.id}
                                ref={active ? selected : undefined}
                                className={cn(
                                    'flex items-center gap-1 rounded-lg px-2 py-1',
                                    active ? 'bg-accent text-accent-foreground' : 'hover:bg-muted',
                                )}
                            >
                                {renamingId === chat.id ? (
                                    <form
                                        className="flex min-w-0 flex-1 items-center gap-1"
                                        onSubmit={(event) => {
                                            event.preventDefault();
                                            saveRename(chat.id);
                                        }}
                                    >
                                        <Input
                                            aria-label="Conversation title"
                                            value={renameTitle}
                                            maxLength={255}
                                            onChange={(event) => setRenameTitle(event.target.value)}
                                            className="min-w-0 flex-1"
                                            autoFocus
                                        />
                                        <button
                                            type="submit"
                                            aria-label="Save title"
                                            disabled={!renameTitle.trim()}
                                            className="grid size-11 cursor-pointer place-items-center rounded-md text-primary hover:bg-background disabled:opacity-50 lg:size-8"
                                        >
                                            <Check className="size-4" aria-hidden="true" />
                                        </button>
                                        <button
                                            type="button"
                                            aria-label="Cancel rename"
                                            onClick={() => setRenamingId(null)}
                                            className="grid size-11 cursor-pointer place-items-center rounded-md text-muted-foreground hover:bg-background lg:size-8"
                                        >
                                            <X className="size-4" aria-hidden="true" />
                                        </button>
                                    </form>
                                ) : (
                                    <>
                                        <Link
                                            href={routes.withQuery(routes.family.ai.index(slug), {
                                                conversation: chat.id,
                                            })}
                                            aria-current={active ? 'page' : undefined}
                                            className="min-w-0 flex-1 py-1.5"
                                            onClick={(event) => {
                                                if (
                                                    active &&
                                                    mobileOpen &&
                                                    !event.metaKey &&
                                                    !event.ctrlKey &&
                                                    !event.shiftKey
                                                ) {
                                                    event.preventDefault();
                                                    back();
                                                }
                                            }}
                                        >
                                            <p className="line-clamp-2 text-sm font-medium [overflow-wrap:anywhere]">
                                                {title}
                                            </p>
                                            <p className="mt-0.5 text-xs text-muted-foreground">
                                                {formatRelativeTime(chat.updated_at)}
                                                {chat.read_only ? ' · Read-only' : ''}
                                            </p>
                                        </Link>
                                        {!chat.read_only && (
                                            <div className="flex shrink-0 items-center">
                                                <button
                                                    type="button"
                                                    aria-label={`Rename conversation “${title}”`}
                                                    onClick={() => {
                                                        setRenamingId(chat.id);
                                                        setRenameTitle(chat.title);
                                                    }}
                                                    className="grid size-11 cursor-pointer place-items-center rounded-md text-muted-foreground hover:bg-background lg:size-8"
                                                >
                                                    <Edit2 className="size-4" aria-hidden="true" />
                                                </button>
                                                <button
                                                    type="button"
                                                    aria-label={`Delete conversation “${title}”`}
                                                    onClick={() => setDeleting(chat)}
                                                    className="grid size-11 cursor-pointer place-items-center rounded-md text-destructive hover:bg-background lg:size-8"
                                                >
                                                    <Trash2 className="size-4" aria-hidden="true" />
                                                </button>
                                            </div>
                                        )}
                                    </>
                                )}
                            </div>
                        );
                    })}
                </div>
                <div className="shrink-0 border-t border-border p-3 text-xs group-data-compact/viewport:hidden">
                    <div className="flex items-center justify-between text-muted-foreground">
                        Monthly AI quota
                        <span className="font-medium text-foreground tabular-money">
                            {quota.used}
                            {quota.limit !== null ? ` / ${quota.limit}` : ' used'}
                        </span>
                    </div>
                    {quota.limit !== null && (
                        <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-muted">
                            <div
                                className={cn(
                                    'h-full rounded-full',
                                    quota.exhausted ? 'bg-destructive' : quotaPct >= 80 ? 'bg-warning' : 'bg-primary',
                                )}
                                style={{ width: `${quotaPct}%` }}
                            />
                        </div>
                    )}
                </div>
            </aside>
            <ConfirmDialog
                open={deleting !== null}
                onClose={() => setDeleting(null)}
                onConfirm={() => {
                    if (!deleting) return;
                    const targetId = deleting.id;
                    router.delete(routes.family.ai.conversationDestroy(slug, targetId), {
                        preserveScroll: true,
                        onSuccess: () => {
                            setDeleting(null);
                            if (activeId === targetId) router.get(routes.family.ai.index(slug));
                        },
                    });
                }}
                destructive
                title="Delete conversation?"
                description="This conversation and all of its messages will be permanently removed."
                confirmLabel="Delete"
            >
                <p className="text-sm font-medium [overflow-wrap:anywhere]">{deleting && chatTitle(deleting)}</p>
            </ConfirmDialog>
        </>
    );
});
