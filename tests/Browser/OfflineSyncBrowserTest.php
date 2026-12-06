<?php

declare(strict_types=1);

use App\Enums\ReconciliationPeriodStatus;
use App\Enums\Role;
use App\Models\Expense;
use App\Models\Family;
use App\Models\FundAdjustment;
use App\Models\ReconciliationPeriod;
use App\Support\EffectiveLedger;

describe('Offline Manual Entry & Sync (Browser)', function () {
    beforeEach(function () {
        $this->family = createBrowserFamily([
            'name' => 'Offline Sync Browser Family',
            'currency' => 'NGN',
        ]);
        $this->admin = createBrowserAdmin($this->family);
    });

    it('queues an expense offline without altering canonical balance, syncs sequentially on reconnect, and avoids duplicates', function () {
        FundAdjustment::factory()->create([
            'family_id' => $this->family->id,
            'amount' => 5000,
            'description' => 'Opening fund',
            'recorded_by' => $this->admin->id,
            'recorded_at' => now()->toDateString(),
        ]);

        $page = loginBrowserAs($this->admin);
        $page->navigate(route('expenses.create', ['current_family' => $this->family->slug]))
            ->assertSee('Record Expense');

        // Go offline via Playwright browser context
        $page->offline();
        $page->script('() => window.dispatchEvent(new Event("offline"))');
        $page->waitForText("You're offline");
        $page->assertSee('Queue Offline Expense');

        fillBrowserFieldWithoutChange($page, '#amount', '1200');
        fillBrowserFieldWithoutChange($page, '#description', 'Offline Generator Fuel');
        fillBrowserFieldWithoutChange($page, '#spent_at', now()->toDateString());
        $page->click('[data-test="queue-offline-expense-btn"]');

        // Queue drawer opens showing separate Pending Totals and 1 pending item
        $page->waitForText('Offline Entry Queue');
        $page->assertSee('Pending Offline Totals (not yet posted)')
            ->assertSee('Offline Generator Fuel')
            ->assertSee('Waiting to sync sequentially');

        // Canonical balance on server remains untouched while offline
        expect(Expense::query()->where('family_id', $this->family->id)->count())->toBe(0)
            ->and(app(EffectiveLedger::class)->balance($this->family->id))->toBe(5000);

        // Reconnect and allow sequential sync to complete
        $page->online();
        $page->script('() => window.dispatchEvent(new Event("online"))');
        $page->waitForText('Posted: Offline Generator Fuel');

        expect(Expense::query()->where('family_id', $this->family->id)->count())->toBe(1)
            ->and(app(EffectiveLedger::class)->balance($this->family->id))->toBe(3800);

        // Repeat online events create zero duplicates
        $page->script(<<<'JS'
            async () => {
                window.dispatchEvent(new Event('online'));
                await new Promise((r) => setTimeout(r, 400));
            }
        JS);

        expect(Expense::query()->where('family_id', $this->family->id)->count())->toBe(1);
        $page->assertNoJavaScriptErrors();
    });

    it('surfaces closed-period conflicts cleanly and recovers via Edit and retry with a new UUID', function () {
        $closedDate = now()->subDays(10)->toDateString();
        $openDate = now()->toDateString();

        ReconciliationPeriod::factory()->create([
            'family_id' => $this->family->id,
            'starts_at' => now()->subDays(20)->toDateString(),
            'ends_at' => now()->subDays(5)->toDateString(),
            'status' => ReconciliationPeriodStatus::Closed,
        ]);

        $page = loginBrowserAs($this->admin);
        $page->navigate(route('expenses.create', ['current_family' => $this->family->slug]))
            ->assertSee('Record Expense');

        // Go offline and queue an entry dated in the closed reconciliation period
        $page->offline();
        $page->script('() => window.dispatchEvent(new Event("offline"))');
        $page->waitForText("You're offline");

        fillBrowserFieldWithoutChange($page, '#amount', '750');
        fillBrowserFieldWithoutChange($page, '#description', 'Closed Period Supply');
        fillBrowserFieldWithoutChange($page, '#spent_at', $closedDate);
        $page->click('[data-test="queue-offline-expense-btn"]');

        $page->waitForText('Offline Entry Queue');

        // Reconnect -> server rejects with closed_period conflict
        $page->online();
        $page->script('() => window.dispatchEvent(new Event("online"))');
        $page->waitForText('closed reconciliation period');
        $page->assertSee('Edit & retry (new ID)');

        expect(Expense::query()->where('family_id', $this->family->id)->count())->toBe(0);

        // Edit the conflicted entry with an open date and retry (new UUID)
        $page->click('[data-test="offline-edit-conflict-btn"]');
        $page->script(sprintf(<<<'JS'
            () => {
                const dateInput = document.querySelector('input[id^="edit-date-"]');
                if (dateInput) {
                    dateInput.value = %s;
                    dateInput.dispatchEvent(new Event('input', { bubbles: true }));
                }
            }
        JS, json_encode($openDate, JSON_THROW_ON_ERROR)));
        $page->click('[data-test="offline-save-retry-btn"]');

        $page->waitForText('Posted: Closed Period Supply');

        expect(Expense::query()->where('family_id', $this->family->id)->count())->toBe(1);
        $page->assertNoJavaScriptErrors();
    });

    it('clears IndexedDB mutations and inertia-pages caches on family switch', function () {
        $secondFamily = Family::factory()->create(['name' => 'Second Offline Family']);
        $this->admin->ensureFamilyMembership($secondFamily, Role::Admin);

        $page = loginBrowserAs($this->admin);
        $page->navigate(route('expenses.create', ['current_family' => $this->family->slug]))
            ->assertSee('Record Expense');

        // Go offline and queue an entry in Family 1
        $page->offline();
        $page->script('() => window.dispatchEvent(new Event("offline"))');
        $page->waitForText("You're offline");

        fillBrowserFieldWithoutChange($page, '#amount', '400');
        fillBrowserFieldWithoutChange($page, '#description', 'Family One Private Expense');
        fillBrowserFieldWithoutChange($page, '#spent_at', now()->toDateString());
        $page->click('[data-test="queue-offline-expense-btn"]');

        $page->waitForText('Family One Private Expense');

        // Seed a synthetic inertia-pages cache entry and confirm both exist before switching families
        $beforeCount = $page->script(<<<'JS'
            async () => {
                if ('caches' in window) {
                    const cache = await caches.open('inertia-pages-v4');
                    await cache.put('/synthetic-family-one', new Response('ok'));
                }
                return await new Promise((resolve) => {
                    const req = indexedDB.open('familyfund-offline-v1', 1);
                    req.onsuccess = () => {
                        const db = req.result;
                        const tx = db.transaction('mutations', 'readonly');
                        const getAll = tx.objectStore('mutations').getAll();
                        getAll.onsuccess = () => {
                            const count = getAll.result.length;
                            db.close();
                            resolve(count);
                        };
                    };
                });
            }
        JS);

        expect($beforeCount)->toBe(1);

        // Come online cleanly, navigate to Dashboard, and switch to Family 2
        $page->online();
        $page->navigate(route('dashboard', ['current_family' => $this->family->slug]))
            ->assertSee($this->family->name);
        $page->click('[data-test="family-switcher"]');
        $page->waitForText($secondFamily->name);
        $page->click($secondFamily->name);
        $page->script(sprintf(<<<'JS'
            async () => {
                const targetSlug = %s;
                const deadline = Date.now() + 8000;
                while (!window.location.pathname.includes(targetSlug) && Date.now() < deadline) {
                    await new Promise((r) => setTimeout(r, 50));
                }
            }
        JS, json_encode($secondFamily->slug, JSON_THROW_ON_ERROR)));
        $page->waitForText($secondFamily->name);

        $afterState = $page->script(<<<'JS'
            async () => {
                let hasSyntheticFamilyOne = false;
                if ('caches' in window) {
                    const cacheKeys = await caches.keys();
                    if (cacheKeys.includes('inertia-pages-v4')) {
                        const cache = await caches.open('inertia-pages-v4');
                        hasSyntheticFamilyOne = Boolean(await cache.match('/synthetic-family-one'));
                    }
                }
                const idbCount = await new Promise((resolve) => {
                    const req = indexedDB.open('familyfund-offline-v1', 1);
                    req.onsuccess = () => {
                        const db = req.result;
                        const tx = db.transaction('mutations', 'readonly');
                        const getAll = tx.objectStore('mutations').getAll();
                        getAll.onsuccess = () => {
                            const count = getAll.result.length;
                            db.close();
                            resolve(count);
                        };
                    };
                });

                return { hasSyntheticFamilyOne, idbCount };
            }
        JS);

        expect($afterState)->toBe([
            'hasSyntheticFamilyOne' => false,
            'idbCount' => 0,
        ]);
        $page->assertNoJavaScriptErrors();
    });
});
