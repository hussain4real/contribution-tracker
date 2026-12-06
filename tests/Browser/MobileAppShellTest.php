<?php

declare(strict_types=1);

use App\Features\AiAssistant;
use App\Models\PlatformPlan;
use App\Support\PlatformPlanCatalog;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Str;
use Laravel\Pennant\Feature;

describe('Mobile app shell', function () {
    beforeEach(function () {
        $aiPlan = PlatformPlan::create([
            'name' => 'Growth',
            'slug' => PlatformPlanCatalog::Growth,
            'price' => 7500,
            'max_members' => 75,
            'features' => [
                PlatformPlanCatalog::BasicContributions,
                PlatformPlanCatalog::ManualPayments,
                PlatformPlanCatalog::OnlinePayments,
                PlatformPlanCatalog::AiAssistant,
            ],
            'is_active' => true,
            'sort_order' => 2,
        ]);

        $this->family = createBrowserFamily([
            'platform_plan_id' => $aiPlan->id,
            'subscription_status' => 'active',
        ]);
        $this->admin = createBrowserAdmin($this->family, [
            'name' => 'Admin User',
            'email' => 'admin@test.com',
        ]);

        Feature::for($this->admin)->activate(AiAssistant::class);
        Feature::flushCache();
        Cache::put('paystack_banks', [], now()->addDay());
    });

    it('shows role-aware mobile tabs and the more sheet', function () {
        $page = visit('/login')->on()->iPhone15Pro();

        $page->script("localStorage.setItem('familyfunds_floating_ai_position', JSON.stringify({x: 10000, y: 10000}))");
        $page->fill('email', 'admin@test.com')
            ->fill('password', 'password')
            ->click('Log in')
            ->assertSee('Dashboard')
            ->assertSee('Register')
            ->assertSee('Payments')
            ->assertSee('Notifications')
            ->assertSee('More')
            ->click('Payments')
            ->assertAttribute(
                'nav[aria-label="Mobile navigation"] a[href$="/payments"]',
                'aria-current',
                'page',
            )
            ->assertScript(<<<'JS'
                () => {
                    const nav = document.querySelector('nav[aria-label="Mobile navigation"]');
                    const launcher = document.querySelector('button[aria-label="Open AI assistant"]');
                    const more = nav?.querySelector('button');
                    if (!launcher || !more) return false;
                    const rect = more.getBoundingClientRect();
                    const hit = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
                    return more.contains(hit) && launcher.getBoundingClientRect().bottom <= nav.getBoundingClientRect().top;
                }
            JS)
            ->click('More')
            ->assertSee('Admin User')
            ->assertSee('admin@test.com')
            ->assertSee('Settings')
            ->assertSee('Log out')
            ->assertSee('Members')
            ->assertSee('My Contributions')
            ->assertSee('Family Admin')
            ->assertSee('Get started')
            ->assertSee('Goals')
            ->assertSee('Family Settings')
            ->assertSee('Legal')
            ->assertSee('Privacy Policy')
            ->assertSee('Terms of Service')
            ->assertNoJavaScriptErrors();
    });

    it('shows a draggable floating AI assistant entry point', function () {
        $page = visit('/login')->on()->iPhone15Pro();

        $page->fill('email', 'admin@test.com')
            ->fill('password', 'password')
            ->click('Log in')
            ->assertAttribute(
                'button[aria-label="Open AI assistant"]',
                'type',
                'button',
            )
            ->assertScript(<<<'JS'
                async () => {
                    const button = document.querySelector('button[aria-label="Open AI assistant"]');

                    if (!button) {
                        return false;
                    }

                    const before = button.getBoundingClientRect();
                    const startX = before.left + 30;
                    const startY = before.top + 30;
                    const endX = Math.max(40, startX - 80);
                    const endY = Math.max(40, startY - 70);

                    button.dispatchEvent(new PointerEvent('pointerdown', {
                        pointerId: 7,
                        pointerType: 'touch',
                        clientX: startX,
                        clientY: startY,
                        button: 0,
                        bubbles: true,
                    }));

                    window.dispatchEvent(new PointerEvent('pointermove', {
                        pointerId: 7,
                        pointerType: 'touch',
                        clientX: endX,
                        clientY: endY,
                        button: -1,
                        buttons: 1,
                        bubbles: true,
                        cancelable: true,
                    }));

                    window.dispatchEvent(new PointerEvent('pointerup', {
                        pointerId: 7,
                        pointerType: 'touch',
                        clientX: endX,
                        clientY: endY,
                        button: 0,
                        bubbles: true,
                    }));

                    await new Promise((resolve) => requestAnimationFrame(resolve));

                    const after = button.getBoundingClientRect();
                    const stored = localStorage.getItem('familyfunds_floating_ai_position_mobile');

                    return stored !== null && Math.abs(after.left - before.left) > 20;
                }
            JS)
            ->click('button[aria-label="Open AI assistant"]')
            ->assertPathIs("/{$this->family->slug}/ai")
            ->assertNoJavaScriptErrors();
    });

    it('shows notification badges in the mobile bottom navigation', function () {
        $this->admin->notifications()->create([
            'id' => (string) Str::uuid(),
            'type' => 'App\\Notifications\\ContributionReminderNotification',
            'data' => [
                'contribution_id' => 1,
                'family_name' => 'Test Family',
                'period_label' => 'May 2026',
                'amount_owed' => 4000,
                'due_date' => '2026-05-25',
                'type' => 'reminder',
            ],
        ]);

        $page = visit('/login')->on()->iPhone15Pro();

        $page->fill('email', 'admin@test.com')
            ->fill('password', 'password')
            ->click('Log in')
            ->assertSeeIn('nav[aria-label="Mobile navigation"] a[href$="/notifications"]', '1')
            ->assertNoJavaScriptErrors();
    });

    it('renders the dedicated notifications page on mobile', function () {
        $member = createBrowserMember($this->family);
        $member->notifications()->create([
            'id' => (string) Str::uuid(),
            'type' => 'App\\Notifications\\ContributionReminderNotification',
            'data' => [
                'contribution_id' => 1,
                'family_name' => 'Test Family',
                'period_label' => 'May 2026',
                'amount_owed' => 4000,
                'due_date' => '2026-05-25',
                'type' => 'follow_up',
            ],
        ]);

        $page = visit('/login')->on()->iPhone15Pro();

        $page->fill('email', $member->email)
            ->fill('password', 'password')
            ->click('Log in')
            ->assertSee('Dashboard')
            ->click('More')
            ->assertSee('Goals')
            ->assertScript(<<<'JS'
                () => {
                    const links = Array.from(document.querySelectorAll('[role="dialog"] a'));
                    const urls = links.map((link) => link.getAttribute('href'));
                    return new Set(urls).size === urls.length
                        && urls.filter((url) => url?.endsWith('/goals')).length === 1;
                }
            JS)
            ->click('[role="dialog"] button[aria-label="Close"], [data-slot="sheet-close"]')
            ->click('nav[aria-label="Mobile navigation"] a[href$="/notifications"]')
            ->assertPathIs("/{$this->family->slug}/notifications")
            ->assertSee('Notification Center')
            ->assertSee('Example email reminder')
            ->assertSee('contribution for '.$this->family->name.' is due on [due date]')
            ->assertSee('Timeline')
            ->assertSee('May 2026')
            ->assertSee('Due today')
            ->assertNoJavaScriptErrors();
    });

    it('keeps role-aware desktop navigation available', function () {
        $page = visit('/login');

        $page->fill('email', 'admin@test.com')
            ->fill('password', 'password')
            ->click('Log in')
            ->assertSee('Dashboard')
            ->assertSee('Members')
            ->assertSee('Payments')
            ->assertScript(<<<'JS'
                () => Array.from(document.querySelectorAll('a')).some((link) => {
                    return link.textContent?.trim() === 'Pay'
                        && link.getAttribute('href')?.endsWith('/pay');
                })
            JS)
            ->assertSee('Family Admin')
            ->assertSee('Family Settings')
            ->assertNoJavaScriptErrors();
    });

    it('only marks the matching sibling navigation item active', function () {
        $superAdmin = createBrowserSuperAdmin($this->family, [
            'email' => 'super@test.com',
        ]);

        Feature::for($superAdmin)->activate(AiAssistant::class);
        Feature::flushCache();

        $page = visit('/login');

        $page->fill('email', 'super@test.com')
            ->fill('password', 'password')
            ->click('Log in')
            ->assertSee('Dashboard')
            ->navigate("/{$this->family->slug}/family/invitations")
            ->assertScript(<<<'JS'
                () => {
                    const familySettings = document.querySelector('a[href$="/family/settings"]');
                    const invitations = document.querySelector('a[href$="/family/invitations"]');

                    return familySettings?.dataset.active !== 'true'
                        && invitations?.dataset.active === 'true';
                }
            JS)
            ->navigate("/{$this->family->slug}/dashboard")
            ->assertScript(<<<'JS'
                () => {
                    const platformAdmin = document.querySelector('a[href$="/platform"]');
                    const platformUsers = document.querySelector('a[href$="/platform/users"]');

                    return platformAdmin?.dataset.active !== 'true'
                        && platformUsers === null;
                }
            JS)
            ->assertNoJavaScriptErrors();
    });

    it('opens the platform admin link as a full page visit', function () {
        $superAdmin = createBrowserSuperAdmin($this->family, [
            'email' => 'platform-link@test.com',
        ]);

        $page = loginBrowserAs($superAdmin)->navigate("/{$this->family->slug}/dashboard");

        $page->assertSee('Platform Admin')
            ->assertScript(<<<'JS'
                () => Array.from(document.querySelectorAll('a')).some((link) => {
                    return link.textContent?.trim() === 'Pay'
                        && link.getAttribute('href')?.endsWith('/pay');
                })
            JS)
            ->click('Platform Admin')
            ->assertPathIs('/platform')
            ->assertSee('Platform Overview')
            ->assertNoJavaScriptErrors();
    });
});
