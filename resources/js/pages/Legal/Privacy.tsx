import { Head, Link } from '@inertiajs/react';
import { ArrowLeft } from 'lucide-react';
import { AppLogo } from '@/components/AppLogo';
import { AnalyticsPreferences } from '@/components/PublicAnalytics';
import { ThemeToggle } from '@/components/ThemeToggle';
import { routes } from '@/lib/routes';

export default function Privacy() {
    return (
        <>
            <Head title="Privacy Policy" />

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
                            Privacy Policy
                        </h1>
                        <p className="mt-2 text-sm text-muted-foreground">Last updated December 31, 2026</p>
                    </div>

                    <div className="mt-8 space-y-8 text-sm leading-relaxed text-muted-foreground">
                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">1. Information We Collect</h2>
                            <p>
                                FamilyFund collects information you provide directly when creating an account, including
                                your name, email address, and optional WhatsApp phone number. We also store financial
                                records related to family contributions, payments, proofs, and expenses that you or your
                                family officers record within the application.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">2. How We Use Your Information</h2>
                            <p>We use the information we collect to:</p>
                            <ul className="list-disc space-y-1.5 pl-5">
                                <li>Provide, maintain, and improve the FamilyFund service</li>
                                <li>Track and manage family contribution records, receipts, and payments</li>
                                <li>Generate financial reports and summaries for your family group</li>
                                <li>Send reminders and important notifications you opt into</li>
                                <li>Protect the security and integrity of your account</li>
                            </ul>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">3. Information Sharing</h2>
                            <p>
                                Your financial data and personal information are shared only with authorized members of
                                your family group according to your family’s visibility settings. We do not sell, trade,
                                or transfer your personal information to third parties for advertising. We use service
                                providers for email, WhatsApp, AI assistance, payment processing and the public site
                                analytics described below. We may also share information when required by law.
                            </p>
                            <p>
                                When you choose contacts in the invitation form, your device handles the selection and
                                suggests country codes for local numbers. The names you see when reviewing multiple
                                contacts stay on your device. FamilyFund receives only the destinations you confirm. We
                                don’t upload your address book or contact files.
                            </p>
                            <p>
                                When you share multiple contact cards with the WhatsApp Assistant, we use the names on
                                those cards only in your private preview. FamilyFund handles shared cards and direct
                                invitation commands without AI. For conversational invitations, we replace detected
                                phone numbers and email addresses with placeholders before asking our AI provider to
                                interpret the request. Names you type in the message may be included. A preview expires
                                after ten minutes. After you confirm, we store each invitation and send a private link
                                to each recipient without including the names from your contacts.
                            </p>
                            <p>
                                Our AI provider can transcribe voice notes, interpret your current WhatsApp message and
                                write replies or draft wording for you to share. For up to five minutes, it may receive
                                the previous topic and period, such as payments in March, to understand a follow-up. We
                                don’t send it your earlier messages or ledger results. FamilyFund keeps assistant
                                questions and replies out of the shared family inbox. To answer follow-up questions, it
                                keeps encrypted references to the topic, period, member, campaign installment, online
                                payment, expense request, proof or receipt for up to five minutes. When you ask to
                                review a numbered item, FamilyFund looks it up locally. The AI provider does not receive
                                the stored receipt or the details we show you. When an officer confirms reminders,
                                recipients receive individual messages and the usual delivery records appear in
                                FamilyFund.
                            </p>
                            <p>
                                If you caption a receipt photo with SCAN, FamilyFund asks for permission before reading
                                the amount and date on our server. We do not send the photo to an AI provider. We keep
                                an encrypted draft for up to ten minutes. Only a separate confirmation saves the receipt
                                to your payment proofs and shares it with reviewing officers. You can check your own
                                contribution and campaign submissions and review feedback in the linked chat.
                            </p>
                            <p>
                                If you enable spoken replies in your profile, FamilyFund can answer a voice note with
                                private text followed by a short audio reply. FamilyFund generates the audio on its own
                                server and sends it through WhatsApp. It can include advice and financial amounts.
                                Transaction previews and confirmations stay text-only. You can turn spoken replies off
                                at any time.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">4. Data Security</h2>
                            <p>
                                We implement appropriate safeguards to protect your information, including encrypted
                                HTTPS transport, secure password hashing, encrypted two-factor authentication secrets,
                                and WebAuthn passkeys. No method of internet transmission is 100% secure, so we
                                encourage enabling two-factor authentication or a passkey.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">5. Data Retention</h2>
                            <p>
                                We retain your personal data for as long as your account is active or needed to provide
                                services. You may request deletion of your data at any time by visiting our{' '}
                                <Link href={routes.dataDeletion()} className="font-medium text-primary hover:underline">
                                    Data Deletion
                                </Link>{' '}
                                page.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">6. Your Rights</h2>
                            <p>You have the right to:</p>
                            <ul className="list-disc space-y-1.5 pl-5">
                                <li>Access the personal data we hold about you</li>
                                <li>Request correction of inaccurate data</li>
                                <li>Request deletion or anonymization of your data</li>
                                <li>Withdraw consent for optional reminders and notifications at any time</li>
                            </ul>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">7. Cookies and analytics</h2>
                            <p>
                                We use essential cookies to keep you signed in and protect forms. We store your theme
                                and analytics choices in this browser.
                            </p>
                            <p>
                                We use Cloudflare Web Analytics without tracking cookies to measure visits and page
                                performance on the public home, pricing and new family registration pages.
                            </p>
                            <p>
                                If you allow Google Analytics, Google uses first-party cookies to measure visits,
                                campaign links and completed family registrations on those pages. We keep your choice
                                for 180 days. You can decline or withdraw it here without affecting your account.
                            </p>
                            <p>
                                We keep these analytics tools off signed-in pages and invitation links. We do not send
                                form entries, family names, contribution records or payment amounts to them.
                            </p>
                            <AnalyticsPreferences />
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">8. Changes to This Policy</h2>
                            <p>
                                We may update this Privacy Policy from time to time. Changes will be posted on this page
                                with an updated “Last updated” date.
                            </p>
                        </section>

                        <section className="space-y-2.5">
                            <h2 className="text-lg font-semibold text-foreground">9. Contact Us</h2>
                            <p>
                                If you have questions about this Privacy Policy, please contact us at{' '}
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
                            <Link href={routes.terms()} className="hover:text-foreground">
                                Terms of Service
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
