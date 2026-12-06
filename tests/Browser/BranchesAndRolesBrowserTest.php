<?php

declare(strict_types=1);

use App\Models\FamilyBranch;
use App\Models\PlatformPlan;
use Database\Seeders\PlatformPlanSeeder;

describe('Organization branches & custom roles workflows (Browser)', function () {
    beforeEach(function () {
        $this->seed(PlatformPlanSeeder::class);
    });

    it('lets an organization owner enable branches, create chapters, create custom roles, and switch branch filters', function () {
        $orgPlan = PlatformPlan::query()->where('slug', 'organization')->firstOrFail();

        $family = createBrowserFamily([
            'name' => 'Unity Organization',
            'platform_plan_id' => $orgPlan->id,
            'subscription_status' => 'active',
        ]);

        $owner = createBrowserAdmin($family, [
            'name' => 'Org Owner',
            'email' => 'org-owner-browser@example.com',
        ]);

        createBrowserMember($family, [
            'name' => 'Chapter Member',
            'email' => 'chapter-member-browser@example.com',
        ]);

        $page = loginBrowserAs($owner);

        // 1. Branches page: enable branches & create a second branch
        $page->navigate(route('branches.index', ['current_family' => $family->slug]))
            ->assertSee('Organization Branches')
            ->assertSee('Enable Multi-Branch Operations')
            ->assertNoJavaScriptErrors();

        $page->click('Enable Branches')
            ->assertSee('Head Office')
            ->assertNoJavaScriptErrors();

        $page->click('New Branch')
            ->fill('#branch-name', 'West Chapter')
            ->fill('#branch-code', 'WEST')
            ->click('Create Branch')
            ->assertSee('West Chapter')
            ->assertSee('WEST')
            ->assertNoJavaScriptErrors();

        $westBranch = FamilyBranch::query()
            ->where('family_id', $family->id)
            ->where('name', 'West Chapter')
            ->firstOrFail();

        // 2. Roles page: verify built-in templates & create a custom branch-scoped role
        $page->navigate(route('roles.index', ['current_family' => $family->slug]))
            ->assertSee('Roles & Permissions')
            ->assertSee('Owner')
            ->assertSee('Administrator')
            ->assertSee('Financial Secretary')
            ->assertSee('Member')
            ->assertNoJavaScriptErrors();

        $page->click('New Custom Role')
            ->fill('#role-name', 'Branch Collector')
            ->click('View all members')
            ->click('Record manual payments & adjustments')
            ->click('Create Role')
            ->assertSee('Branch Collector')
            ->assertSee('Branch-Scoped')
            ->assertNoJavaScriptErrors();

        // 3. Dashboard & Reports branch filter switching
        $page->navigate(route('dashboard', ['current_family' => $family->slug]))
            ->assertPresent('#branch-filter-select')
            ->select('#branch-filter-select', (string) $westBranch->id)
            ->assertSee('0 active members')
            ->assertNoJavaScriptErrors();

        expect($page->script('() => window.location.search'))->toContain('branch_id='.$westBranch->id);

        $page->navigate(route('reports.index', ['current_family' => $family->slug]))
            ->assertPresent('#branch-filter-select')
            ->assertNoJavaScriptErrors();

        expect($page->script("() => document.querySelector('#branch-filter-select')?.textContent ?? ''"))->toContain('West Chapter');
    });

    it('blocks non-organization families from branch and role management screens', function () {
        $freePlan = PlatformPlan::query()->where('slug', 'free')->firstOrFail();

        $family = createBrowserFamily([
            'name' => 'Free Tier Family',
            'platform_plan_id' => $freePlan->id,
            'subscription_status' => 'active',
        ]);

        $admin = createBrowserAdmin($family, [
            'name' => 'Free Admin',
            'email' => 'free-admin-browser@example.com',
        ]);

        $page = loginBrowserAs($admin);

        $page->navigate(route('branches.index', ['current_family' => $family->slug]))
            ->assertDontSee('Enable Multi-Branch Operations')
            ->assertNoJavaScriptErrors();

        $page->navigate(route('roles.index', ['current_family' => $family->slug]))
            ->assertDontSee('New Custom Role')
            ->assertNoJavaScriptErrors();
    });
});
