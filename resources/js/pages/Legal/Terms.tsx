import { Head, Link } from '@inertiajs/react';
import { ArrowLeft } from 'lucide-react';
import { AppLogo } from '@/components/AppLogo';
import { ThemeToggle } from '@/components/ThemeToggle';
import { routes } from '@/lib/routes';

export default function Terms() {
    return (
        <>
            <Head title="Terms of Service" />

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
                            Terms of Service
                        </h1>
                        <p className="mt-2 text-sm text-muted-foreground">Last updated: March 17, 2026</p>
                    </div>

                    <div className="mt-8 space-y-8 text-sm leading-relaxed text-muted-foreground">
                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">1. Acceptance of Terms</h2>
                            <p>
                                By accessing or using FamilyFund, you agree to be bound by these Terms of Service. If
                                you do not agree to these terms, please do not use the service.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">2. Description of Service</h2>
                            <p>
                                FamilyFund is a contribution tracking application that enables families, community
                                associations, and member groups to manage monthly dues, record payments, track expenses,
                                reconcile accounts, and monitor shared funds.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">3. User Accounts</h2>
                            <p>
                                To use FamilyFund, you must create an account with accurate and complete information.
                                You are responsible for:
                            </p>
                            <ul className="list-disc space-y-1.5 pl-5">
                                <li>Maintaining the security of your password, passkeys, and two-factor codes</li>
                                <li>All activities that occur under your account</li>
                                <li>Notifying us promptly of any unauthorized access</li>
                            </ul>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">4. Acceptable Use</h2>
                            <p>You agree not to:</p>
                            <ul className="list-disc space-y-1.5 pl-5">
                                <li>Use the service for any illegal or unauthorized purpose</li>
                                <li>Attempt to gain unauthorized access to any part of the service</li>
                                <li>Interfere with or disrupt the service or its infrastructure</li>
                                <li>Upload malicious code or attempt to compromise account or system security</li>
                            </ul>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">5. Data Accuracy</h2>
                            <p>
                                You are responsible for the accuracy of the financial data entered into FamilyFund,
                                including contribution amounts, payment records, and expense entries. FamilyFund is a
                                record-keeping tool and does not provide financial, tax, or legal advice.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">6. Intellectual Property</h2>
                            <p>
                                The FamilyFund service, including its design, features, and software, is owned by us and
                                protected by applicable intellectual property laws. Your family’s financial data remains
                                yours.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">7. Service Availability</h2>
                            <p>
                                We strive to maintain high availability of the service but do not guarantee
                                uninterrupted access. Maintenance or updates may temporarily affect availability.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">8. Limitation of Liability</h2>
                            <p>
                                FamilyFund is provided “as is” without warranties of any kind. We are not liable for
                                indirect, incidental, or consequential damages arising from your use of the service,
                                including data discrepancies.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">9. Termination</h2>
                            <p>
                                We may suspend or terminate access for violation of these terms. You may also request
                                account deletion at any time through our{' '}
                                <Link href={routes.dataDeletion()} className="font-medium text-primary hover:underline">
                                    Data Deletion
                                </Link>{' '}
                                process.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">10. Changes to Terms</h2>
                            <p>
                                We reserve the right to modify these terms from time to time. Continued use of the
                                service after updates constitutes acceptance of the revised terms.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">11. Contact Us</h2>
                            <p>
                                If you have questions about these Terms of Service, please contact us at{' '}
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
                            <Link href={routes.dataDeletion()} className="hover:text-foreground">
                                Data Deletion
                            </Link>
                        </div>
                    </div>
                </main>
            </div>
        </>
    );
}
