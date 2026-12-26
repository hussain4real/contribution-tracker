import { Link, router } from '@inertiajs/react';
import { LogOut, Mail, MessageCircle, ShieldCheck, UserPlus } from 'lucide-react';
import { Alert, Badge, buttonClasses, Button } from '@/components/ui';
import { useAppProps } from '@/hooks/useAppProps';
import { AuthLayout } from '@/layouts/AuthLayout';
import { routes } from '@/lib/routes';

interface InvitationProp {
    token: string;
    email: string | null;
    delivery_method: string;
    whatsapp_phone: string | null;
    family_name: string;
    role_label: string;
}

interface AcceptInvitationProps {
    invitation: InvitationProp;
}

export default function AcceptInvitation({ invitation }: AcceptInvitationProps) {
    const { auth } = useAppProps();
    const user = auth.user;

    const contact =
        invitation.delivery_method === 'whatsapp' && invitation.whatsapp_phone
            ? invitation.whatsapp_phone
            : invitation.email;

    const registerHref = routes.withQuery(routes.register(), {
        invitation_token: invitation.token,
        email: invitation.email ?? undefined,
    });

    const handleLogout = () => {
        router.post(routes.logout());
    };

    return (
        <AuthLayout
            title={`Join ${invitation.family_name}`}
            heading={`You're invited to ${invitation.family_name}`}
            description="Accept this invitation to join the shared family ledger."
            footer={
                <Link href={routes.home()} className="hover:text-foreground">
                    ← Return to home
                </Link>
            }
        >
            <div className="space-y-5">
                <div className="rounded-lg border border-border bg-muted/40 p-4">
                    <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0">
                            <p className="text-xs font-medium tracking-wider text-muted-foreground uppercase">
                                Family group
                            </p>
                            <p className="mt-1 truncate text-base font-semibold text-foreground">
                                {invitation.family_name}
                            </p>
                        </div>
                        <Badge variant="default" icon={<ShieldCheck className="h-3.5 w-3.5" />}>
                            {invitation.role_label}
                        </Badge>
                    </div>

                    {contact && (
                        <div className="mt-3 flex items-center gap-2 border-t border-border pt-3 text-xs text-muted-foreground">
                            {invitation.delivery_method === 'whatsapp' ? (
                                <MessageCircle className="h-3.5 w-3.5 shrink-0 text-primary" aria-hidden="true" />
                            ) : (
                                <Mail className="h-3.5 w-3.5 shrink-0 text-primary" aria-hidden="true" />
                            )}
                            <span className="truncate">Sent to {contact}</span>
                        </div>
                    )}
                </div>

                {user ? (
                    <div className="space-y-4">
                        <Alert variant="warning" title="Signed in as a different account">
                            You are currently signed in as{' '}
                            <span className="font-medium text-foreground">{user.email}</span>. Sign out to log in or
                            register with the invited contact.
                        </Alert>

                        <Button
                            type="button"
                            variant="outline"
                            className="w-full"
                            leftIcon={<LogOut className="h-4 w-4" />}
                            onClick={handleLogout}
                        >
                            Sign out and switch account
                        </Button>
                    </div>
                ) : (
                    <div className="space-y-3">
                        <Link
                            href={registerHref}
                            className={buttonClasses({ variant: 'primary', className: 'w-full' })}
                        >
                            <UserPlus className="h-4 w-4" aria-hidden="true" />
                            <span>Create account &amp; join</span>
                        </Link>

                        <Link
                            href={routes.login()}
                            className={buttonClasses({ variant: 'outline', className: 'w-full' })}
                        >
                            I already have an account — Log in
                        </Link>

                        <p className="text-center text-xs leading-relaxed text-muted-foreground">
                            {invitation.email
                                ? 'Be sure to use the email address that received this invitation.'
                                : 'After signing in with the invited account, you will be added automatically.'}
                        </p>
                    </div>
                )}
            </div>
        </AuthLayout>
    );
}
