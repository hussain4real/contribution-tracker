import { Bot, Check, Copy, ExternalLink, Volume2 } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Alert, Badge, Button, buttonClasses } from '@/components/ui';
import { routes } from '@/lib/routes';

interface LinkStatus {
    userId: number;
    businessPhone?: string;
    family?: string;
    linked: boolean;
    treasurer: boolean;
    linkId?: number;
    familyId?: number;
    canSubmitProof: boolean;
    canPayOnline: boolean;
    canCheckPayments: boolean;
    canViewCampaigns: boolean;
    canRemind: boolean;
    canInvite: boolean;
    canTransact: boolean;
    transactionsEnabled: boolean;
    spokenReplies: boolean;
    speechAvailable: boolean;
    expired?: boolean;
    expiresAt?: string;
    unavailable?: string;
    code?: string;
}

type Action = 'GET' | 'POST' | 'DELETE' | 'PUT';
type PreferenceChange = Pick<LinkStatus, 'linkId' | 'familyId'> & {
    action: 'enable' | 'disable' | 'enable_spoken_replies' | 'disable_spoken_replies';
};

async function requestStatus(
    method: Action,
    userId: number,
    signal: AbortSignal,
    change?: PreferenceChange,
): Promise<LinkStatus> {
    const token = document.cookie.match(/(?:^|;\s*)XSRF-TOKEN=([^;]+)/);
    const response = await fetch(routes.settings.whatsapp.assistant(), {
        method,
        credentials: 'same-origin',
        redirect: 'error',
        cache: 'no-store',
        headers: {
            Accept: 'application/json',
            'Content-Type': 'application/json',
            'X-Requested-With': 'XMLHttpRequest',
            'X-XSRF-TOKEN': token ? decodeURIComponent(token[1]) : '',
        },
        body: method === 'GET' ? undefined : JSON.stringify({ userId, ...change }),
        signal,
    });
    if (response.status === 403 && change)
        throw new Error('Your link or permissions have changed. Refresh the connection and check the family.');
    if (response.status === 429) throw new Error('Too many attempts. Wait a few minutes and try again.');
    if (response.status === 422) {
        const { errors } = await response.json();
        throw new Error(errors?.whatsapp?.[0] ?? 'Check your profile and try again.');
    }
    if (!response.ok) throw new Error('Unable to check your WhatsApp connection. Reload the page and try again.');
    const state: LinkStatus = await response.json();
    if (state.userId !== userId) throw new Error('Your account has changed. Reload this page.');
    return state;
}

export function WhatsAppAssistant({ userId, verified }: { userId: number; verified: boolean }) {
    const [state, setState] = useState<LinkStatus>();
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);
    const [copied, setCopied] = useState(false);
    const current = useRef<AbortController | null>(null);

    const update = useCallback(
        async (method: Action, change?: PreferenceChange) => {
            current.current?.abort();
            const controller = new AbortController();
            current.current = controller;
            if (method !== 'GET') {
                setBusy(true);
                setCopied(false);
            }
            try {
                const next = await requestStatus(
                    method,
                    userId,
                    AbortSignal.any([controller.signal, AbortSignal.timeout(12000)]),
                    change,
                );
                if (controller.signal.aborted) return;
                setState((previous) => {
                    if (
                        method === 'GET' &&
                        !next.linked &&
                        !next.unavailable &&
                        next.expiresAt &&
                        previous?.expiresAt === next.expiresAt
                    ) {
                        return { ...next, code: previous.code };
                    }
                    return next;
                });
                setError('');
            } catch (err) {
                if (controller.signal.aborted) return;
                setState(undefined);
                setError(err instanceof Error ? err.message : 'Unable to check your WhatsApp connection.');
            } finally {
                if (!controller.signal.aborted) {
                    current.current = null;
                    setBusy(false);
                }
            }
        },
        [userId],
    );

    const pending = Boolean(state?.expiresAt && !state.linked);
    useEffect(() => {
        void update('GET');
        return () => current.current?.abort();
    }, [update]);

    useEffect(() => {
        const refresh = () => {
            if (!document.hidden && !current.current) void update('GET');
        };
        window.addEventListener('focus', refresh);
        const timer = pending || state?.linked ? window.setInterval(refresh, pending ? 5000 : 60000) : undefined;
        return () => {
            window.removeEventListener('focus', refresh);
            window.clearInterval(timer);
        };
    }, [pending, state?.linked, update]);

    const openChat = state?.businessPhone && (
        <a
            href={`https://wa.me/${state.businessPhone}`}
            target="_blank"
            rel="noopener noreferrer"
            className={buttonClasses({ variant: 'outline', size: 'sm' })}
        >
            Open WhatsApp <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
        </a>
    );

    if (!verified) {
        return openChat ? (
            <div className="space-y-2 text-sm text-muted-foreground">
                <p>
                    Before requesting a code, send “Hi” to FamilyFund on WhatsApp from the number above so we can reply.
                </p>
                {openChat}
            </div>
        ) : null;
    }

    const copy = async () => {
        if (!state?.code) return;
        try {
            await navigator.clipboard.writeText(`LINK ${state.code}`);
            setCopied(true);
        } catch {
            setError('Select and copy the message manually.');
        }
    };

    return (
        <section aria-labelledby="whatsapp-assistant-title" className="space-y-3 border-t border-border pt-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 id="whatsapp-assistant-title" className="flex items-center gap-2 text-sm font-semibold">
                    <Bot aria-hidden="true" className="h-4 w-4 text-primary" />
                    WhatsApp Assistant
                </h3>
                <span role="status">
                    {state?.linked && !state.unavailable && <Badge variant="success">Connected</Badge>}
                    {state?.linked && state.unavailable && <Badge variant="secondary">Paused</Badge>}
                    {state?.expired && <Badge variant="secondary">Code expired</Badge>}
                    {pending && !state?.unavailable && <Badge variant="secondary">Waiting for your message</Badge>}
                </span>
            </div>
            {error && <Alert variant="destructive">{error}</Alert>}
            {!state &&
                (error ? (
                    <Button variant="outline" size="sm" onClick={() => void update('GET')}>
                        Retry
                    </Button>
                ) : (
                    <p className="text-sm text-muted-foreground">Checking connection…</p>
                ))}
            {state?.unavailable && <p className="text-sm text-muted-foreground">{state.unavailable}</p>}
            {state && !state.unavailable && (
                <div className="space-y-2 text-sm text-muted-foreground">
                    <p>
                        Ask about your balance, unpaid months, payments and receipts in{' '}
                        <strong className="text-foreground">{state.family}</strong>. For five minutes, you can follow up
                        with “What about last month?”
                    </p>
                    <p>
                        You can type or record a WhatsApp voice note up to 60 seconds (2 MB). Our AI provider
                        transcribes the recording. Your questions stay out of the family inbox. Always type transaction
                        confirmations.
                    </p>
                    {state.linked && state.canPayOnline && (
                        <p>
                            Send <strong>PAY</strong> to choose unpaid months or <strong>PAY March</strong> for one
                            month. Sign in to FamilyFund to review the fees and pay. Keep card details out of chat.
                        </p>
                    )}
                    {state.linked && state.canCheckPayments && (
                        <p>
                            Send <strong>STATUS</strong> to check your online payments. Use <strong>STATUS #42</strong>{' '}
                            with the payment number shown to find its receipt.
                        </p>
                    )}
                    {state.linked && state.canViewCampaigns && (
                        <p>
                            Send <strong>CAMPAIGNS</strong> for your personal and shared household balances.
                            {state.canPayOnline && ' Each open installment has its own payment link.'}
                        </p>
                    )}
                    {state.treasurer && (
                        <p>
                            Send <strong>SUMMARY</strong> for this month’s contributions or <strong>REPORT</strong> for
                            the monthly report. Your role determines which details you can see.
                        </p>
                    )}
                    {state.linked && state.canSubmitProof && (
                        <>
                            <p>
                                Send <strong>PROOFS</strong> for recent submissions or <strong>PROOF #42</strong> with
                                your proof number for the status and any rejection reason.
                                {state.canViewCampaigns && (
                                    <>
                                        {' '}
                                        Use <strong>CAMPAIGN PROOFS</strong> for campaigns only.
                                    </>
                                )}
                            </p>
                            <details className="rounded-lg border border-border px-3">
                                <summary className="cursor-pointer py-3 font-medium text-primary">
                                    Send a transfer receipt
                                </summary>
                                <div className="space-y-3 pb-3">
                                    <p>
                                        <strong className="text-foreground">Contributions</strong>
                                        <br />
                                        Attach a JPG, PNG or PDF up to 10 MB with a caption like{' '}
                                        <strong>PROOF 4000</strong>. Replace 4000 with your amount. To read the amount
                                        and date from a photo, use <strong>SCAN</strong>.
                                    </p>
                                    {state.canViewCampaigns && (
                                        <p>
                                            <strong className="text-foreground">Campaigns</strong>
                                            <br />
                                            Get your item number from <strong>CAMPAIGNS</strong>. Use{' '}
                                            <strong>PROOF CAMPAIGN #42 4000</strong> with your item number and amount,
                                            or <strong>SCAN CAMPAIGN #42</strong> for a photo.
                                        </p>
                                    )}
                                    <p>
                                        For a scan, type the <strong>READ</strong> code to let FamilyFund read the photo
                                        on its server. Check the preview. Only confirmation shares your receipt with
                                        officers. Your balance changes after approval.
                                    </p>
                                </div>
                            </details>
                        </>
                    )}
                    {state.linked ? (
                        <p>
                            Send <strong>HELP</strong> for commands, <strong>FAMILIES</strong> to switch or{' '}
                            <strong>HUMAN</strong> to request a reply from a family officer.
                        </p>
                    ) : (
                        <p>
                            Only link a private device. Our AI provider interprets questions written in your own words.
                            Typed commands such as BALANCE skip AI. Replies count toward your family’s WhatsApp
                            allowance.
                        </p>
                    )}
                </div>
            )}
            {state?.linked && ((state.speechAvailable && !state.unavailable) || state.spokenReplies) && (
                <div className="space-y-2 rounded-lg border border-border p-3 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                        <h4 className="flex items-center gap-2 font-medium">
                            <Volume2 aria-hidden="true" className="h-4 w-4 text-primary" />
                            Spoken replies
                        </h4>
                        <span role="status">
                            <Badge
                                variant={
                                    state.spokenReplies && state.speechAvailable && !state.unavailable
                                        ? 'success'
                                        : 'secondary'
                                }
                            >
                                {state.spokenReplies
                                    ? state.speechAvailable && !state.unavailable
                                        ? 'On'
                                        : 'Paused'
                                    : 'Off'}
                            </Badge>
                        </span>
                    </div>
                    <p id="spoken-replies-description" className="text-muted-foreground">
                        {state.spokenReplies ? (
                            <>
                                Your voice notes can receive an extra audio summary
                                {state.family && (
                                    <>
                                        {' '}
                                        for <strong>{state.family}</strong>
                                    </>
                                )}
                                . Turn this off for text only.
                            </>
                        ) : (
                            <>
                                Get a short audio summary alongside the private text answer when you ask about{' '}
                                <strong>{state.family}</strong> by voice.
                            </>
                        )}{' '}
                        The AI voice can read financial amounts aloud. Listen in private. Each audio reply counts as
                        another WhatsApp message.
                    </p>
                    <Button
                        size="sm"
                        variant="outline"
                        aria-describedby="spoken-replies-description"
                        loading={busy}
                        disabled={busy || (!state.spokenReplies && !!state.unavailable)}
                        onClick={() =>
                            void update('PUT', {
                                linkId: state.linkId,
                                familyId: state.familyId,
                                action: state.spokenReplies ? 'disable_spoken_replies' : 'enable_spoken_replies',
                            })
                        }
                    >
                        {state.spokenReplies ? 'Disable spoken replies' : 'Enable spoken replies'}
                    </Button>
                </div>
            )}
            {state?.linked && (state.canTransact || state.transactionsEnabled) && (
                <div className="space-y-2 rounded-lg border border-border p-3 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                        <h4 className="font-medium">Officer transactions</h4>
                        <span role="status">
                            <Badge variant={state.transactionsEnabled && state.canTransact ? 'success' : 'secondary'}>
                                {state.transactionsEnabled ? (state.canTransact ? 'Enabled' : 'Paused') : 'Off'}
                            </Badge>
                        </span>
                    </div>
                    <p className="text-muted-foreground">
                        {state.transactionsEnabled && !state.canTransact ? (
                            <>
                                Your current permissions in <strong>{state.family}</strong> don’t allow officer
                                transactions. You can turn them off here.
                            </>
                        ) : state.transactionsEnabled ? (
                            <>
                                Send <strong>TRANSACTIONS</strong> in WhatsApp to see your options for{' '}
                                <strong>{state.family}</strong>. Turning this off cancels your pending confirmation.
                            </>
                        ) : (
                            <>
                                Allow this WhatsApp number to record payments, expenses or approvals for{' '}
                                <strong>{state.family}</strong> within your role. Only enable this on a private device.
                            </>
                        )}{' '}
                        {state.canInvite && (
                            <>
                                Share up to 20 contacts together or send <strong>INVITE</strong> followed by numbers or
                                emails separated by commas. Check the country codes and the role before confirming.
                                Everyone defaults to Member.{' '}
                            </>
                        )}
                        {state.canRemind && (
                            <>
                                Send <strong>REMIND</strong> to preview WhatsApp contribution reminders. Check each
                                recipient and balance before sending.{' '}
                            </>
                        )}
                        {state.canTransact && 'Type the confirmation within 10 minutes or send CANCEL.'}
                    </p>
                    <Button
                        size="sm"
                        variant="outline"
                        loading={busy}
                        disabled={busy || (!state.transactionsEnabled && !!state.unavailable)}
                        onClick={() =>
                            void update('PUT', {
                                linkId: state.linkId,
                                familyId: state.familyId,
                                action: state.transactionsEnabled ? 'disable' : 'enable',
                            })
                        }
                    >
                        {state.transactionsEnabled ? 'Disable transactions' : 'Enable transactions'}
                    </Button>
                </div>
            )}
            {state && (state.linked || !state.unavailable) && (
                <p className="text-sm text-muted-foreground">
                    Once linked, you stay connected until you send <strong>UNLINK</strong>, disconnect here or change
                    your WhatsApp number.
                </p>
            )}
            {(state?.linked || pending || state?.expired) && (
                <p className="text-xs text-muted-foreground">
                    After you disconnect, regular messages go to the family inbox. Reminder settings stay the same.
                </p>
            )}
            {state?.code && (
                <div className="space-y-3 rounded-lg border border-border bg-muted/40 p-4 text-sm">
                    <p>
                        Send this exact message from your verified number to FamilyFund on WhatsApp within 10 minutes.
                        Never share it with anyone else.
                    </p>
                    <div className="flex flex-wrap items-center gap-3">
                        <code className="select-all font-mono text-lg font-semibold tracking-wide">
                            LINK {state.code}
                        </code>
                        <Button
                            variant="outline"
                            size="sm"
                            onClick={() => void copy()}
                            leftIcon={copied ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
                        >
                            {copied ? 'Copied' : 'Copy message'}
                        </Button>
                    </div>
                </div>
            )}
            {state && (
                <div className="flex flex-wrap items-center gap-2">
                    {(state.linked || state.code) && openChat}
                    {!state.linked && !state.unavailable && !state.code && (
                        <Button size="sm" loading={busy} onClick={() => void update('POST')}>
                            {pending ? 'Get a new code' : 'Get a link code'}
                        </Button>
                    )}
                    {(state.linked || pending || state.expired) && (
                        <Button variant="outline" size="sm" loading={busy} onClick={() => void update('DELETE')}>
                            {state.linked ? 'Disconnect assistant' : 'Cancel link'}
                        </Button>
                    )}
                </div>
            )}
        </section>
    );
}
