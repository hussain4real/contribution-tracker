import { Head, Link } from '@inertiajs/react';
import { ArrowLeft, Mail, Users } from 'lucide-react';
import { AppLogo } from '@/components/AppLogo';
import { ThemeToggle } from '@/components/ThemeToggle';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui';
import { routes } from '@/lib/routes';

export default function DataDeletion() {
    return (
        <>
            <Head title="Data Deletion" />

            <div className="flex min-h-dvh flex-col bg-background text-foreground">
                <header className="border-b border-border/70 bg-background/85 backdrop-blur-md">
                    <div className="mx-auto flex h-16 max-w-3xl items-center justify-between px-4 sm:px-6">
                        <Link href={routes.home()}>
                            <AppLogo compact />
                        </Link>
                        <ThemeToggle />
                    </div>
                </header>

                <main className="mx-auto w-full max-w-3xl flex-1 px-4 py-12 sm:px-6">
                    <div className="border-b border-border pb-6">
                        <h1 className="font-serif text-3xl tracking-tight text-foreground sm:text-4xl">
                            Data Deletion
                        </h1>
                        <p className="mt-2 text-sm text-muted-foreground">Last updated: March 17, 2026</p>
                    </div>

                    <div className="mt-8 space-y-8 text-sm leading-relaxed text-muted-foreground">
                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">How to Delete Your Data</h2>
                            <p>
                                At FamilyFund, we respect your right to control your personal data. You can request
                                deletion of your account and associated personal information at any time.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">What Gets Deleted</h2>
                            <p>When your request is completed, the following will be permanently removed:</p>
                            <ul className="list-disc space-y-1.5 pl-5">
                                <li>
                                    Your account information (name, email address, password, passkeys, and 2FA data)
                                </li>
                                <li>Your notification preferences and browser push subscriptions</li>
                                <li>Your verified WhatsApp contact information</li>
                                <li>Your active sessions and personal preferences</li>
                                <li>
                                    Contribution and payment records where deletion is legally and financially allowed
                                </li>
                            </ul>
                        </section>

                        <section className="space-y-4">
                            <h2 className="text-lg font-semibold text-foreground">How to Request Deletion</h2>

                            <div className="grid gap-4 sm:grid-cols-2">
                                <Card>
                                    <CardHeader>
                                        <CardTitle className="flex items-center gap-2 text-base">
                                            <Mail className="h-4 w-4 text-primary" aria-hidden="true" />
                                            <span>Option 1: Email Request</span>
                                        </CardTitle>
                                    </CardHeader>
                                    <CardContent className="space-y-2 text-sm text-muted-foreground">
                                        <p>
                                            Send an email to{' '}
                                            <a
                                                href="mailto:aminuhussain22@gmail.com?subject=Data%20Deletion%20Request"
                                                className="font-medium text-primary hover:underline"
                                            >
                                                aminuhussain22@gmail.com
                                            </a>{' '}
                                            with the subject line “Data Deletion Request” and include:
                                        </p>
                                        <ul className="list-disc space-y-1 pl-5">
                                            <li>Your full name</li>
                                            <li>The email address linked to your account</li>
                                        </ul>
                                    </CardContent>
                                </Card>

                                <Card>
                                    <CardHeader>
                                        <CardTitle className="flex items-center gap-2 text-base">
                                            <Users className="h-4 w-4 text-primary" aria-hidden="true" />
                                            <span>Option 2: Family Admin</span>
                                        </CardTitle>
                                    </CardHeader>
                                    <CardContent className="space-y-2 text-sm text-muted-foreground">
                                        <p>
                                            If you belong to an active family group, ask your family admin to archive
                                            your membership. You can also delete an account without financial history
                                            directly from{' '}
                                            <Link
                                                href={routes.settings.profile.edit()}
                                                className="font-medium text-primary hover:underline"
                                            >
                                                Account Settings
                                            </Link>
                                            .
                                        </p>
                                    </CardContent>
                                </Card>
                            </div>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">Processing Time</h2>
                            <p>
                                Data deletion requests are processed within 30 days. You will receive a confirmation
                                email once your request has been completed.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">Important Notes</h2>
                            <ul className="list-disc space-y-1.5 pl-5">
                                <li>
                                    Data deletion is{' '}
                                    <strong className="font-semibold text-foreground">permanent</strong> and cannot be
                                    undone.
                                </li>
                                <li>
                                    Accounts with recorded contribution or payment history may be anonymized instead of
                                    hard-deleted so shared family audit totals remain accurate.
                                </li>
                                <li>
                                    We may retain limited records if required by law or legitimate compliance
                                    obligations (such as fraud prevention or legal holds).
                                </li>
                            </ul>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">Contact Us</h2>
                            <p>
                                Questions about data deletion? Contact us at{' '}
                                <a
                                    href="mailto:aminuhussain22@gmail.com"
                                    className="font-medium text-primary hover:underline"
                                >
                                    aminuhussain22@gmail.com
                                </a>
                                .
                            </p>
                        </section>
                    </div>

                    <div className="mt-12 flex flex-wrap items-center justify-between gap-4 border-t border-border pt-6 text-xs text-muted-foreground">
                        <Link href={routes.home()} className="inline-flex items-center gap-1.5 hover:text-foreground">
                            <ArrowLeft className="h-3.5 w-3.5" aria-hidden="true" />
                            <span>Back to home</span>
                        </Link>
                        <div className="flex items-center gap-4">
                            <Link href={routes.privacy()} className="hover:text-foreground">
                                Privacy Policy
                            </Link>
                            <Link href={routes.terms()} className="hover:text-foreground">
                                Terms of Service
                            </Link>
                        </div>
                    </div>
                </main>
            </div>
        </>
    );
}
