import { router } from '@inertiajs/react';
import {
    ArrowDown,
    Bot,
    ChevronDown,
    CheckCircle2,
    Loader2,
    MessagesSquare,
    Mic,
    MicOff,
    Paperclip,
    Send,
    ShieldAlert,
    Sparkles,
    Square,
    User,
    UserPlus,
    Wrench,
    XCircle,
} from 'lucide-react';
import { Marked } from 'marked';
import { memo, useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { ChatHistory, NewChatLink, type ConversationSummary, type QuotaStatus } from '@/components/ChatHistory';
import { InvitationDialog, type InvitationOptions } from '@/components/InvitationDialog';
import {
    Alert,
    Badge,
    Button,
    Card,
    CardContent,
    CardDescription,
    CardHeader,
    CardTitle,
    Textarea,
} from '@/components/ui';
import { useChatScroll } from '@/hooks/useChatScroll';
import { useAppProps } from '@/hooks/useAppProps';
import { AppLayout } from '@/layouts/AppLayout';
import {
    invitationListPrompt,
    isContactInvitePrompt,
    maxInvitationContacts,
    type InvitationDestination,
} from '@/lib/invitationContacts';
import { routes } from '@/lib/routes';
import { cn } from '@/lib/utils';

interface MessageItem {
    id: string;
    role: 'user' | 'assistant' | 'tool' | 'system' | (string & {});
    content: string;
    created_at: string;
    tool_calls?: Record<string, unknown>[];
    tool_results?: Record<string, unknown>[];
}

interface PendingCallInfo {
    id: string;
    tool: string;
    arguments: Record<string, unknown>;
    reason?: string;
}

interface PendingApprovalState {
    conversation_id: string;
    message_id: string;
    expired: boolean;
    calls: PendingCallInfo[];
}

interface AiChatProps {
    conversations: ConversationSummary[];
    messages: MessageItem[];
    activeConversationId: string | null;
    memberNames: string[];
    pendingApproval: PendingApprovalState | null;
    readOnly: boolean;
    invitationOptions: InvitationOptions | null;
    openInvite: boolean;
    transcriptionAvailable: boolean;
    aiQuota: QuotaStatus;
    suggestedPrompts: string[];
}

const ALLOWED_TAGS = new Set([
    'p',
    'br',
    'strong',
    'b',
    'em',
    'i',
    'del',
    'code',
    'pre',
    'ul',
    'ol',
    'li',
    'blockquote',
    'h1',
    'h2',
    'h3',
    'h4',
    'h5',
    'h6',
    'table',
    'thead',
    'tbody',
    'tr',
    'th',
    'td',
    'a',
    'hr',
]);

function escapeHtml(raw: string): string {
    return raw
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#39;');
}

function isSafeHref(href: string | null | undefined): string | null {
    if (!href) return null;
    const trimmed = href.trim();
    if (!trimmed) return null;
    if (trimmed.startsWith('/') && !trimmed.startsWith('//')) return trimmed;
    try {
        const url = new URL(trimmed);
        if (url.protocol === 'http:' || url.protocol === 'https:' || url.protocol === 'mailto:') {
            return url.toString();
        }
    } catch {
        return null;
    }
    return null;
}

const safeMarked = new Marked({
    gfm: true,
    breaks: true,
    renderer: {
        html({ text }) {
            return escapeHtml(text);
        },
        image({ text }) {
            return escapeHtml(text || '');
        },
        link({ href, title, tokens }) {
            const label = this.parser.parseInline(tokens);
            const safeUrl = isSafeHref(href);
            if (!safeUrl) {
                return label;
            }
            const titleAttr = title ? ` title="${escapeHtml(title)}"` : '';
            const external = !safeUrl.startsWith('/');
            const relAttr = external ? ' target="_blank" rel="noopener noreferrer nofollow"' : '';
            return `<a href="${escapeHtml(safeUrl)}"${titleAttr}${relAttr}>${label}</a>`;
        },
    },
});

function sanitizeRenderedHtml(html: string): string {
    if (typeof window === 'undefined' || typeof DOMParser === 'undefined') {
        return html
            .replace(/<script[\s\S]*?>[\s\S]*?<\/script>/gi, '')
            .replace(/<style[\s\S]*?>[\s\S]*?<\/style>/gi, '')
            .replace(/<iframe[\s\S]*?>[\s\S]*?<\/iframe>/gi, '')
            .replace(/<svg[\s\S]*?>[\s\S]*?<\/svg>/gi, '')
            .replace(/\son[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, '');
    }

    const doc = new DOMParser().parseFromString(html, 'text/html');
    const cleanNode = (node: Node): void => {
        for (const child of Array.from(node.childNodes)) {
            if (child.nodeType === Node.ELEMENT_NODE) {
                const el = child as Element;
                const tag = el.tagName.toLowerCase();
                if (!ALLOWED_TAGS.has(tag)) {
                    if (
                        tag === 'script' ||
                        tag === 'style' ||
                        tag === 'iframe' ||
                        tag === 'object' ||
                        tag === 'embed'
                    ) {
                        el.remove();
                    } else {
                        const textNode = doc.createTextNode(el.textContent ?? '');
                        el.replaceWith(textNode);
                    }
                    continue;
                }

                for (const attr of Array.from(el.attributes)) {
                    const name = attr.name.toLowerCase();
                    if (tag === 'a' && (name === 'href' || name === 'title' || name === 'target' || name === 'rel')) {
                        if (name === 'href') {
                            const safe = isSafeHref(attr.value);
                            if (!safe) el.removeAttribute('href');
                            else el.setAttribute('href', safe);
                        }
                        continue;
                    }
                    if (tag === 'code' && name === 'class' && /^language-[a-z0-9_-]+$/i.test(attr.value)) {
                        continue;
                    }
                    el.removeAttribute(attr.name);
                }

                cleanNode(el);
            } else if (child.nodeType === Node.COMMENT_NODE) {
                child.remove();
            }
        }
    };

    cleanNode(doc.body);
    return doc.body.innerHTML;
}

function renderSafeMarkdown(markdown: string): string {
    if (!markdown) return '';
    const raw = safeMarked.parse(markdown, { async: false });
    return sanitizeRenderedHtml(typeof raw === 'string' ? raw : '');
}

function readXsrfToken(): string {
    if (typeof document === 'undefined') return '';
    const match = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    return match ? decodeURIComponent(match[1]) : '';
}

function humanizeToolName(name: string): string {
    return name
        .replace(/[_-]+/g, ' ')
        .replace(/([a-z])([A-Z])/g, '$1 $2')
        .replace(/\b\w/g, (ch) => ch.toUpperCase())
        .trim();
}

function InvitationApproval({ args, family }: { args: Record<string, unknown>; family: string }) {
    const value = (key: string) => (typeof args[key] === 'string' ? args[key].trim() : '');
    const role = value('role') || 'member';
    const whatsapp = value('delivery_method') === 'whatsapp';
    const destinations =
        Array.isArray(args.contacts) && args.contacts.length
            ? args.contacts.map(String)
            : [value(whatsapp ? 'whatsapp_phone' : 'email')];
    return (
        <div className="space-y-1 rounded-md bg-muted p-3 text-sm break-words">
            <p className="font-medium">{family}</p>
            {destinations.length > 1 && <p>{destinations.length} private invitations</p>}
            <ol className="list-decimal space-y-1 pl-5">
                {destinations.map((contact) => (
                    <li key={contact}>
                        {contact.includes('@') ? 'Email' : 'WhatsApp'} · <bdi className="break-all">{contact}</bdi>
                    </li>
                ))}
            </ol>
            <p>
                Role · <strong>{humanizeToolName(role)}</strong>
            </p>
            <p>Contribution tier · {value('category') || 'Assign later'}</p>
            {role !== 'member' && (
                <p className="font-semibold text-destructive">This role grants officer permissions.</p>
            )}
        </div>
    );
}

function SafeMarkdown({ content }: { content: string }) {
    const html = renderSafeMarkdown(content);
    return (
        <div
            className="space-y-2 text-sm leading-relaxed [overflow-wrap:anywhere] [&_a]:font-medium [&_a]:text-primary [&_a]:underline [&_blockquote]:border-l-2 [&_blockquote]:border-border [&_blockquote]:pl-3 [&_blockquote]:text-muted-foreground [&_code]:rounded [&_code]:bg-muted [&_code]:px-1 [&_code]:py-0.5 [&_code]:font-mono [&_code]:text-xs [&_h1]:text-base [&_h1]:font-semibold [&_h2]:text-sm [&_h2]:font-semibold [&_h3]:text-sm [&_h3]:font-medium [&_ol]:list-decimal [&_ol]:space-y-1 [&_ol]:pl-5 [&_pre]:overflow-x-auto [&_pre]:rounded-md [&_pre]:bg-muted [&_pre]:p-3 [&_table]:block [&_table]:w-full [&_table]:overflow-x-auto [&_table]:border-collapse [&_table]:[overflow-wrap:normal] [&_table]:text-xs [&_td]:border [&_td]:border-border [&_td]:px-2 [&_td]:py-1 [&_th]:border [&_th]:border-border [&_th]:bg-muted/60 [&_th]:px-2 [&_th]:py-1 [&_th]:text-left [&_ul]:list-disc [&_ul]:space-y-1 [&_ul]:pl-5"
            dangerouslySetInnerHTML={{ __html: html }}
        />
    );
}

const ChatMessage = memo(function ChatMessage({ msg }: { msg: MessageItem }) {
    const isUser = msg.role === 'user';
    if (msg.role === 'tool' || msg.role === 'system') return null;

    return (
        <div className={cn('flex items-start gap-2 sm:gap-3', isUser && 'flex-row-reverse')}>
            <div
                className={cn(
                    'hidden size-8 shrink-0 items-center justify-center rounded-full sm:flex',
                    isUser ? 'bg-primary text-primary-foreground' : 'bg-accent text-accent-foreground',
                )}
            >
                {isUser ? (
                    <User className="h-4 w-4" aria-hidden="true" />
                ) : (
                    <Bot className="h-4 w-4" aria-hidden="true" />
                )}
            </div>

            <div
                className={cn(
                    'min-w-0 max-w-[90%] rounded-2xl px-3 py-2.5 shadow-xs sm:max-w-[75%] sm:px-4 sm:py-3',
                    isUser
                        ? 'rounded-tr-sm bg-primary text-primary-foreground'
                        : 'rounded-tl-sm border border-border bg-card text-foreground',
                )}
            >
                <span className="sr-only">{isUser ? 'You' : 'FamilyFund AI'}</span>
                {isUser ? (
                    <p className="text-sm leading-relaxed whitespace-pre-wrap [overflow-wrap:anywhere]">
                        {msg.content}
                    </p>
                ) : msg.content ? (
                    <SafeMarkdown content={msg.content} />
                ) : (
                    <span className="inline-flex items-center gap-1.5 text-xs text-muted-foreground">
                        <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                        Thinking…
                    </span>
                )}
            </div>
        </div>
    );
});

export default function AiChat({
    conversations,
    messages: initialMessages,
    activeConversationId: initialActiveId,
    pendingApproval: initialPendingApproval,
    readOnly,
    invitationOptions,
    openInvite,
    transcriptionAvailable,
    aiQuota,
    suggestedPrompts,
}: AiChatProps) {
    const { family } = useAppProps();
    const slug = family?.slug ?? '';

    const [historyOpen, setHistoryOpen] = useState(false);
    const historyButton = useRef<HTMLButtonElement>(null);
    const closeHistory = useCallback(() => {
        setHistoryOpen(false);
        requestAnimationFrame(() => historyButton.current?.focus({ preventScroll: true }));
    }, []);

    const [messages, setMessages] = useState<MessageItem[]>(initialMessages);
    const [activeConversationId, setActiveConversationId] = useState<string | null>(initialActiveId);
    const [pendingApproval, setPendingApproval] = useState<PendingApprovalState | null>(initialPendingApproval);

    const [input, setInput] = useState('');
    const [inviteOpen, setInviteOpen] = useState(openInvite);
    const [inviteContacts, setInviteContacts] = useState<InvitationDestination[]>([]);
    const [isStreaming, setIsStreaming] = useState(false);
    const [streamError, setStreamError] = useState<string | null>(null);
    const [activeToolName, setActiveToolName] = useState<string | null>(null);

    const [decisions, setDecisions] = useState<Record<string, 'approve' | 'deny'>>({});
    const [approvalSubmitting, setApprovalSubmitting] = useState(false);

    const [isRecording, setIsRecording] = useState(false);
    const [isTranscribing, setIsTranscribing] = useState(false);
    const mediaRecorderRef = useRef<MediaRecorder | null>(null);
    const audioChunksRef = useRef<Blob[]>([]);
    const fileInputRef = useRef<HTMLInputElement>(null);
    const abortRef = useRef<AbortController | null>(null);
    const scroll = useChatScroll(messages.length > 0 || Boolean(pendingApproval));
    const { jumpToLatest } = scroll;

    useEffect(() => {
        setMessages(initialMessages);
        setActiveConversationId(initialActiveId);
        setPendingApproval(initialPendingApproval);
        setDecisions({});
        setStreamError(null);
    }, [initialMessages, initialActiveId, initialPendingApproval]);

    useEffect(() => {
        return () => {
            abortRef.current?.abort();
            if (mediaRecorderRef.current?.state === 'recording') {
                mediaRecorderRef.current.stop();
            }
        };
    }, []);

    const consumeSseStream = useCallback(
        async (response: Response, assistantMsgId: string) => {
            const headerConvId = response.headers.get('X-Conversation-Id');
            if (headerConvId) {
                setActiveConversationId(headerConvId);
            }

            if (!response.body) {
                throw new Error('Streaming is not supported in this browser.');
            }

            const reader = response.body.getReader();
            const decoder = new TextDecoder();
            let buffer = '';
            let currentEvent = 'message';
            let sawApproval = false;
            let resolvedConvId = headerConvId;

            const handleEvent = (eventName: string, rawData: string) => {
                if (!rawData) return;
                let data: Record<string, unknown>;
                try {
                    data = JSON.parse(rawData) as Record<string, unknown>;
                } catch {
                    return;
                }

                if (typeof data.conversation_id === 'string' && data.conversation_id) {
                    resolvedConvId = data.conversation_id;
                    setActiveConversationId(data.conversation_id);
                }

                if (eventName === 'text_delta' && typeof data.delta === 'string') {
                    setMessages((prev) =>
                        prev.map((m) => (m.id === assistantMsgId ? { ...m, content: m.content + data.delta } : m)),
                    );
                } else if (eventName === 'tool_call') {
                    const name =
                        (typeof data.tool_name === 'string' && data.tool_name) ||
                        (typeof (data.tool_call as { name?: unknown } | undefined)?.name === 'string'
                            ? String((data.tool_call as { name: string }).name)
                            : '');
                    if (name) setActiveToolName(name);
                } else if (eventName === 'tool_result') {
                    setActiveToolName(null);
                } else if (eventName === 'tool_approval_request' && Array.isArray(data.pending_approvals)) {
                    sawApproval = true;
                    setActiveToolName(null);
                    const calls: PendingCallInfo[] = data.pending_approvals.map((raw) => {
                        const p = raw as {
                            call_id?: string;
                            id?: string;
                            tool_name?: string;
                            tool?: string;
                            arguments?: Record<string, unknown>;
                            message?: string;
                            reason?: string;
                        };
                        return {
                            id: String(p.call_id ?? p.id ?? ''),
                            tool: String(p.tool_name ?? p.tool ?? 'Action'),
                            arguments: p.arguments && typeof p.arguments === 'object' ? p.arguments : {},
                            reason: p.message ?? p.reason,
                        };
                    });
                    setPendingApproval({
                        conversation_id: resolvedConvId ?? '',
                        message_id: '',
                        expired: false,
                        calls,
                    });
                    setDecisions({});
                } else if (eventName === 'stream_end') {
                    setActiveToolName(null);
                    if (typeof data.text === 'string' && data.text.length > 0) {
                        setMessages((prev) =>
                            prev.map((m) =>
                                m.id === assistantMsgId && !m.content ? { ...m, content: String(data.text) } : m,
                            ),
                        );
                    }
                    if (Array.isArray(data.pending_approvals) && data.pending_approvals.length > 0) {
                        sawApproval = true;
                        const calls: PendingCallInfo[] = data.pending_approvals.map((raw) => {
                            const p = raw as {
                                call_id?: string;
                                id?: string;
                                tool_name?: string;
                                tool?: string;
                                arguments?: Record<string, unknown>;
                                message?: string;
                                reason?: string;
                            };
                            return {
                                id: String(p.call_id ?? p.id ?? ''),
                                tool: String(p.tool_name ?? p.tool ?? 'Action'),
                                arguments: p.arguments && typeof p.arguments === 'object' ? p.arguments : {},
                                reason: p.message ?? p.reason,
                            };
                        });
                        setPendingApproval({
                            conversation_id: resolvedConvId ?? '',
                            message_id: '',
                            expired: false,
                            calls,
                        });
                        setDecisions({});
                    }
                } else if (eventName === 'error') {
                    setStreamError(
                        typeof data.message === 'string'
                            ? data.message
                            : 'The assistant encountered an error. Please try again.',
                    );
                }
            };

            while (true) {
                const { value, done } = await reader.read();
                if (done) break;
                buffer += decoder.decode(value, { stream: true });

                const parts = buffer.split('\n\n');
                buffer = parts.pop() ?? '';

                for (const block of parts) {
                    currentEvent = 'message';
                    const dataLines: string[] = [];
                    for (const line of block.split('\n')) {
                        if (line.startsWith('event:')) {
                            currentEvent = line.slice(6).trim();
                        } else if (line.startsWith('data:')) {
                            dataLines.push(line.slice(5).trimStart());
                        }
                    }
                    if (dataLines.length > 0) {
                        handleEvent(currentEvent, dataLines.join('\n'));
                    }
                }
            }

            if (sawApproval && resolvedConvId) {
                router.get(
                    routes.withQuery(routes.family.ai.index(slug), { conversation: resolvedConvId }),
                    {},
                    { preserveScroll: true, replace: true },
                );
            } else {
                router.reload({ only: ['conversations', 'aiQuota', 'pendingApproval'] });
            }
        },
        [slug],
    );

    const canInvite = Boolean(!readOnly && !pendingApproval && invitationOptions && slug);
    const sendMessage = useCallback(
        async (textToSend: string) => {
            const trimmed = textToSend.trim();
            if (!trimmed || isStreaming || readOnly || aiQuota.exhausted) return;

            setStreamError(null);
            const contacts = canInvite ? invitationListPrompt(trimmed) : null;
            if (contacts && contacts.length > maxInvitationContacts) {
                setStreamError(
                    `Invite up to ${maxInvitationContacts} people at a time. Shorten the list and try again.`,
                );
                return;
            }
            setInput('');
            if (canInvite && (contacts || isContactInvitePrompt(trimmed))) {
                setInviteContacts(contacts ?? []);
                setInviteOpen(true);
                return;
            }
            jumpToLatest();
            setIsStreaming(true);
            setActiveToolName(null);

            const nowIso = new Date().toISOString();
            const userMsgId = `local-user-${Date.now()}`;
            const assistantMsgId = `local-assistant-${Date.now()}`;

            setMessages((prev) => [
                ...prev,
                { id: userMsgId, role: 'user', content: trimmed, created_at: nowIso },
                { id: assistantMsgId, role: 'assistant', content: '', created_at: nowIso },
            ]);

            const controller = new AbortController();
            abortRef.current = controller;

            try {
                const res = await fetch(routes.family.ai.chat(slug), {
                    method: 'POST',
                    credentials: 'same-origin',
                    signal: controller.signal,
                    headers: {
                        'Content-Type': 'application/json',
                        Accept: 'text/event-stream',
                        'X-XSRF-TOKEN': readXsrfToken(),
                    },
                    body: JSON.stringify({
                        message: trimmed,
                        conversation_id: activeConversationId ?? '',
                    }),
                });

                if (!res.ok) {
                    let message = 'Unable to reach the assistant right now.';
                    try {
                        const errJson = (await res.json()) as { message?: string };
                        if (errJson?.message) message = errJson.message;
                    } catch {
                        // fallback message
                    }
                    throw new Error(message);
                }

                await consumeSseStream(res, assistantMsgId);
            } catch (err) {
                if ((err as Error).name !== 'AbortError') {
                    setStreamError((err as Error).message || 'Stream interrupted.');
                }
                setMessages((prev) => prev.filter((m) => !(m.id === assistantMsgId && !m.content)));
            } finally {
                setIsStreaming(false);
                setActiveToolName(null);
                abortRef.current = null;
            }
        },
        [
            isStreaming,
            readOnly,
            aiQuota.exhausted,
            canInvite,
            slug,
            activeConversationId,
            consumeSseStream,
            jumpToLatest,
        ],
    );

    const handleSubmit = (e: FormEvent) => {
        e.preventDefault();
        void sendMessage(input);
    };

    const submitApprovalDecisions = async () => {
        if (!pendingApproval || !slug) return;
        const allChosen = pendingApproval.calls.every(
            (call) => decisions[call.id] === 'approve' || decisions[call.id] === 'deny',
        );
        if (!allChosen) return;

        jumpToLatest();
        setApprovalSubmitting(true);
        setStreamError(null);
        setIsStreaming(true);

        const assistantMsgId = `local-resume-${Date.now()}`;
        setMessages((prev) => [
            ...prev,
            { id: assistantMsgId, role: 'assistant', content: '', created_at: new Date().toISOString() },
        ]);

        const controller = new AbortController();
        abortRef.current = controller;

        try {
            const convId = pendingApproval.conversation_id || activeConversationId || '';
            const res = await fetch(routes.family.ai.conversationApprove(slug, convId), {
                method: 'POST',
                credentials: 'same-origin',
                signal: controller.signal,
                headers: {
                    'Content-Type': 'application/json',
                    Accept: 'text/event-stream',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: JSON.stringify({
                    conversation_id: convId,
                    approval_message_id: pendingApproval.message_id,
                    decisions,
                }),
            });

            if (!res.ok) {
                let message = 'Could not submit approval decision.';
                try {
                    const errJson = (await res.json()) as { message?: string };
                    if (errJson?.message) message = errJson.message;
                } catch {
                    // keep fallback
                }
                throw new Error(message);
            }

            setPendingApproval(null);
            setDecisions({});
            await consumeSseStream(res, assistantMsgId);
        } catch (err) {
            if ((err as Error).name !== 'AbortError') {
                setStreamError((err as Error).message || 'Approval resume failed.');
            }
            setMessages((prev) => prev.filter((m) => !(m.id === assistantMsgId && !m.content)));
        } finally {
            setApprovalSubmitting(false);
            setIsStreaming(false);
            abortRef.current = null;
        }
    };

    const transcribeBlob = async (blob: Blob, filename: string, mimeType: string) => {
        setIsTranscribing(true);
        setStreamError(null);
        try {
            const fd = new FormData();
            fd.append('audio', blob, filename);
            fd.append('client_mime_type', mimeType);

            const res = await fetch(routes.family.ai.transcribe(slug), {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    Accept: 'application/json',
                    'X-XSRF-TOKEN': readXsrfToken(),
                },
                body: fd,
            });
            if (!res.ok) {
                let msg = 'Audio transcription failed.';
                try {
                    const data = (await res.json()) as { message?: string };
                    if (data?.message) msg = data.message;
                } catch {
                    // fallback
                }
                throw new Error(msg);
            }
            const data = (await res.json()) as { text?: string };
            if (data.text) {
                setInput((prev) => (prev ? `${prev} ${data.text}` : (data.text ?? '')));
            }
        } catch (err) {
            setStreamError((err as Error).message || 'Could not transcribe audio.');
        } finally {
            setIsTranscribing(false);
        }
    };

    const toggleRecording = async () => {
        if (isRecording) {
            mediaRecorderRef.current?.stop();
            setIsRecording(false);
            return;
        }

        if (
            typeof navigator === 'undefined' ||
            !navigator.mediaDevices?.getUserMedia ||
            typeof MediaRecorder === 'undefined'
        ) {
            fileInputRef.current?.click();
            return;
        }

        try {
            const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
            const recorder = new MediaRecorder(stream);
            audioChunksRef.current = [];
            recorder.ondataavailable = (ev) => {
                if (ev.data.size > 0) audioChunksRef.current.push(ev.data);
            };
            recorder.onstop = () => {
                stream.getTracks().forEach((track) => track.stop());
                const mime = recorder.mimeType || 'audio/webm';
                const blob = new Blob(audioChunksRef.current, { type: mime });
                if (blob.size > 0) {
                    const ext = mime.includes('mp4') ? 'm4a' : mime.includes('ogg') ? 'ogg' : 'webm';
                    void transcribeBlob(blob, `voice-note.${ext}`, mime);
                }
            };
            mediaRecorderRef.current = recorder;
            recorder.start();
            setIsRecording(true);
        } catch {
            setStreamError('Microphone permission denied. You can also attach an audio file.');
        }
    };

    const currentChat = conversations.find((chat) => chat.id === activeConversationId);
    const title = currentChat?.title || (activeConversationId ? 'Untitled chat' : 'New chat');

    return (
        <AppLayout title="AI Assistant" fullWidth fitViewport>
            <div className="flex min-h-0 flex-1 gap-4">
                <ChatHistory
                    slug={slug}
                    conversations={conversations}
                    activeId={activeConversationId}
                    quota={aiQuota}
                    mobileOpen={historyOpen}
                    onBack={closeHistory}
                />
                <section
                    aria-label="AI Assistant"
                    className={cn(
                        'min-w-0 flex-1 flex-col overflow-hidden bg-card md:rounded-lg md:border md:border-border lg:flex',
                        historyOpen ? 'hidden' : 'flex',
                    )}
                >
                    <div className="flex shrink-0 items-center gap-2 border-b border-border px-3 py-2 sm:px-4">
                        <button
                            ref={historyButton}
                            type="button"
                            aria-label="Chats"
                            aria-controls="chat-history"
                            aria-expanded={historyOpen}
                            disabled={isRecording}
                            onClick={() => setHistoryOpen(true)}
                            className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-md text-left lg:hidden"
                        >
                            <MessagesSquare className="size-5 shrink-0 text-primary" aria-hidden="true" />
                            <span className="min-w-0">
                                <span className="flex items-center gap-1 text-xs font-medium text-primary">
                                    Chats <ChevronDown className="size-3.5" aria-hidden="true" />
                                </span>
                                <span className="block truncate text-sm font-semibold">{title}</span>
                            </span>
                        </button>
                        <h1 className="sr-only lg:not-sr-only lg:flex lg:min-w-0 lg:flex-1 lg:items-center lg:gap-2 lg:text-sm lg:font-semibold">
                            <Bot className="size-4 shrink-0 text-primary" aria-hidden="true" />
                            <span className="truncate">{activeConversationId ? title : 'FamilyFund AI Assistant'}</span>
                        </h1>
                        {readOnly && <Badge variant="secondary">Read-only</Badge>}
                        {canInvite && (
                            <Button
                                variant="outline"
                                aria-label="Invite members"
                                className="px-2.5!"
                                leftIcon={<UserPlus className="size-4" aria-hidden="true" />}
                                disabled={isStreaming || isTranscribing || isRecording}
                                onClick={() => setInviteOpen(true)}
                            >
                                <span>
                                    Invite<span className="hidden sm:inline"> members</span>
                                </span>
                            </Button>
                        )}
                        <div className="lg:hidden">
                            <NewChatLink slug={slug} />
                        </div>
                    </div>

                    <div className="relative min-h-0 flex-1 bg-muted/15">
                        <div
                            ref={scroll.panel}
                            tabIndex={0}
                            role="region"
                            aria-label="Chat messages"
                            onScroll={scroll.trackPosition}
                            className="relative h-full overflow-y-auto overscroll-contain [overflow-anchor:none] focus-visible:-outline-offset-2"
                        >
                            <div ref={scroll.content} className="space-y-4 p-3 sm:p-5">
                                {messages.length === 0 && !pendingApproval ? (
                                    <div className="mx-auto flex max-w-2xl flex-col items-center justify-center py-3 text-center sm:py-8">
                                        <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-full bg-primary/10 text-primary">
                                            <Sparkles className="h-6 w-6" aria-hidden="true" />
                                        </div>
                                        <h2 className="text-lg font-semibold text-foreground">
                                            How can I help your family?
                                        </h2>
                                        <p className="mt-1 text-sm text-muted-foreground">
                                            Ask about balances, contributions or expenses, or prepare a draft.
                                        </p>
                                        <div className="mt-4 grid w-full gap-2 sm:grid-cols-2">
                                            {suggestedPrompts.map((prompt) => (
                                                <button
                                                    key={prompt}
                                                    type="button"
                                                    disabled={isStreaming || aiQuota.exhausted}
                                                    onClick={() => void sendMessage(prompt)}
                                                    className="cursor-pointer rounded-lg border border-border bg-card p-3 text-left text-sm font-medium text-foreground shadow-xs transition-colors hover:border-primary/40 hover:bg-accent/40 disabled:opacity-50"
                                                >
                                                    {prompt}
                                                </button>
                                            ))}
                                        </div>
                                    </div>
                                ) : (
                                    messages.map((msg) => <ChatMessage key={msg.id} msg={msg} />)
                                )}

                                {/* Human-in-the-loop Tool Approval Card */}
                                {pendingApproval && pendingApproval.calls.length > 0 && (
                                    <Card
                                        ref={scroll.approval}
                                        className="mx-auto max-w-2xl border-amber-300 [overflow-wrap:anywhere] bg-amber-50/40 dark:border-amber-800/70 dark:bg-amber-950/20"
                                    >
                                        <CardHeader className="max-sm:p-3">
                                            <div className="flex items-start justify-between gap-2">
                                                <CardTitle className="flex items-center gap-2 text-base">
                                                    <ShieldAlert className="h-4 w-4 text-warning" aria-hidden="true" />
                                                    Approval required
                                                </CardTitle>
                                                {pendingApproval.expired && (
                                                    <Badge variant="destructive">Expired</Badge>
                                                )}
                                            </div>
                                            <CardDescription>
                                                {pendingApproval.expired
                                                    ? 'This proposal expired. Ask the assistant to prepare a fresh one before approving.'
                                                    : 'Review every proposed action and its arguments carefully before approving or denying.'}
                                            </CardDescription>
                                        </CardHeader>
                                        <CardContent className="space-y-4 max-sm:px-3 max-sm:pb-3">
                                            {pendingApproval.calls.map((call) => {
                                                const choice = decisions[call.id];
                                                return (
                                                    <div
                                                        key={call.id}
                                                        className="space-y-2.5 rounded-lg border border-border bg-card p-3.5"
                                                    >
                                                        <div className="flex flex-wrap items-center justify-between gap-2">
                                                            <span className="text-sm font-semibold text-foreground">
                                                                {humanizeToolName(call.tool)}
                                                            </span>
                                                            <div className="flex flex-wrap items-center gap-2">
                                                                <Button
                                                                    size="sm"
                                                                    variant={
                                                                        choice === 'approve' ? 'primary' : 'outline'
                                                                    }
                                                                    disabled={
                                                                        pendingApproval.expired || approvalSubmitting
                                                                    }
                                                                    onClick={() =>
                                                                        setDecisions((prev) => ({
                                                                            ...prev,
                                                                            [call.id]: 'approve',
                                                                        }))
                                                                    }
                                                                    leftIcon={
                                                                        <CheckCircle2
                                                                            className="h-3.5 w-3.5"
                                                                            aria-hidden="true"
                                                                        />
                                                                    }
                                                                >
                                                                    Approve
                                                                </Button>
                                                                <Button
                                                                    size="sm"
                                                                    variant={
                                                                        choice === 'deny' ? 'destructive' : 'outline'
                                                                    }
                                                                    disabled={approvalSubmitting}
                                                                    onClick={() =>
                                                                        setDecisions((prev) => ({
                                                                            ...prev,
                                                                            [call.id]: 'deny',
                                                                        }))
                                                                    }
                                                                    leftIcon={
                                                                        <XCircle
                                                                            className="h-3.5 w-3.5"
                                                                            aria-hidden="true"
                                                                        />
                                                                    }
                                                                >
                                                                    Deny
                                                                </Button>
                                                            </div>
                                                        </div>
                                                        {call.reason && (
                                                            <p className="text-xs text-muted-foreground">
                                                                {call.reason}
                                                            </p>
                                                        )}
                                                        {call.tool === 'send_invitation' ? (
                                                            <InvitationApproval
                                                                args={call.arguments}
                                                                family={family?.name ?? ''}
                                                            />
                                                        ) : (
                                                            <pre className="max-h-48 overflow-auto rounded-md bg-muted p-2.5 font-mono text-xs text-foreground">
                                                                {JSON.stringify(call.arguments, null, 2)}
                                                            </pre>
                                                        )}
                                                    </div>
                                                );
                                            })}

                                            <div className="flex justify-end">
                                                <Button
                                                    onClick={() => void submitApprovalDecisions()}
                                                    loading={approvalSubmitting}
                                                    disabled={
                                                        approvalSubmitting ||
                                                        !pendingApproval.calls.every(
                                                            (c) =>
                                                                decisions[c.id] === 'approve' ||
                                                                decisions[c.id] === 'deny',
                                                        )
                                                    }
                                                >
                                                    Submit decision
                                                </Button>
                                            </div>
                                        </CardContent>
                                    </Card>
                                )}

                                {activeToolName && (
                                    <p
                                        role="status"
                                        className="flex items-center gap-1.5 text-xs text-muted-foreground"
                                    >
                                        <Wrench className="size-3 shrink-0 animate-pulse" aria-hidden="true" />
                                        <span className="[overflow-wrap:anywhere]">
                                            Running {humanizeToolName(activeToolName)}…
                                        </span>
                                    </p>
                                )}
                            </div>
                        </div>
                        {scroll.showJump && !pendingApproval && (
                            <button
                                type="button"
                                onClick={scroll.jumpToLatest}
                                aria-label="Jump to latest message"
                                className="absolute bottom-2 left-1/2 grid size-10 -translate-x-1/2 cursor-pointer place-items-center rounded-full border border-border bg-card text-primary shadow-md hover:bg-accent"
                            >
                                <ArrowDown className="size-5" aria-hidden="true" />
                            </button>
                        )}
                    </div>

                    {streamError && (
                        <Alert
                            variant="destructive"
                            className="max-h-[30%] shrink-0 overflow-auto [overflow-wrap:anywhere]"
                            onDismiss={() => setStreamError(null)}
                        >
                            {streamError}
                        </Alert>
                    )}
                    <div className="shrink-0 border-t border-border bg-card p-2.5 sm:p-3">
                        {readOnly ? (
                            <p className="text-center text-xs text-muted-foreground">
                                This chat is read-only. Start a new chat to continue.
                            </p>
                        ) : pendingApproval ? (
                            <p className="text-center text-sm text-muted-foreground">
                                Review the proposed actions above to continue.
                            </p>
                        ) : aiQuota.exhausted ? (
                            <Alert variant="warning" title="Monthly AI quota reached">
                                {aiQuota.error || 'Upgrade your plan or wait until next month.'}
                            </Alert>
                        ) : (
                            <form onSubmit={handleSubmit} className="space-y-1.5">
                                <div className="flex items-end gap-1.5 sm:gap-2">
                                    {transcriptionAvailable && (
                                        <>
                                            <input
                                                ref={fileInputRef}
                                                type="file"
                                                accept="audio/*"
                                                className="hidden"
                                                onChange={(e) => {
                                                    const file = e.target.files?.[0];
                                                    if (file) {
                                                        void transcribeBlob(file, file.name, file.type || 'audio/webm');
                                                    }
                                                    e.target.value = '';
                                                }}
                                            />
                                            <Button
                                                variant={isRecording ? 'destructive' : 'outline'}
                                                size="icon"
                                                title={isRecording ? 'Stop recording' : 'Record voice prompt'}
                                                aria-label={isRecording ? 'Stop recording' : 'Record voice prompt'}
                                                disabled={isStreaming || isTranscribing || aiQuota.exhausted}
                                                onClick={() => void toggleRecording()}
                                            >
                                                {isTranscribing ? (
                                                    <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
                                                ) : isRecording ? (
                                                    <MicOff className="h-4 w-4" aria-hidden="true" />
                                                ) : (
                                                    <Mic className="h-4 w-4" aria-hidden="true" />
                                                )}
                                            </Button>
                                            <Button
                                                variant="ghost"
                                                size="icon"
                                                title="Upload audio file for transcription"
                                                aria-label="Upload audio file"
                                                disabled={isStreaming || isTranscribing || aiQuota.exhausted}
                                                onClick={() => fileInputRef.current?.click()}
                                            >
                                                <Paperclip className="h-4 w-4" aria-hidden="true" />
                                            </Button>
                                        </>
                                    )}

                                    <Textarea
                                        value={input}
                                        onChange={(e) => setInput(e.target.value)}
                                        onKeyDown={(e) => {
                                            if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                                                e.preventDefault();
                                                void sendMessage(input);
                                            }
                                        }}
                                        aria-label="Message AI Assistant"
                                        placeholder="Ask a question…"
                                        rows={1}
                                        maxLength={5000}
                                        disabled={isStreaming || aiQuota.exhausted}
                                        className="max-h-28 min-h-10! min-w-0 flex-1 field-sizing-content resize-none group-data-compact/viewport:max-h-16"
                                    />

                                    {isStreaming ? (
                                        <Button
                                            variant="outline"
                                            size="icon"
                                            aria-label="Stop response"
                                            onClick={() => abortRef.current?.abort()}
                                        >
                                            <Square className="h-4 w-4" aria-hidden="true" />
                                        </Button>
                                    ) : (
                                        <Button
                                            type="submit"
                                            size="icon"
                                            aria-label="Send message"
                                            disabled={!input.trim() || aiQuota.exhausted}
                                        >
                                            <Send className="h-4 w-4" aria-hidden="true" />
                                        </Button>
                                    )}
                                </div>
                                <p className="text-center text-xs text-muted-foreground group-data-compact/viewport:hidden">
                                    Sensitive actions need your approval.
                                </p>
                            </form>
                        )}
                    </div>
                </section>
            </div>

            {canInvite && inviteOpen && invitationOptions && (
                <InvitationDialog
                    key={slug}
                    {...invitationOptions}
                    initialContacts={inviteContacts}
                    onClose={() => {
                        setInviteOpen(false);
                        setInviteContacts([]);
                    }}
                />
            )}
        </AppLayout>
    );
}
