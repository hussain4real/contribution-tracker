<?php

declare(strict_types=1);

use App\Ai\Agents\FamilyAssistant;
use App\Enums\AiActionKind;
use App\Enums\Role;
use App\Features\AiAssistant;
use App\Mail\FamilyInvitationMail;
use App\Models\Contribution;
use App\Models\Expense;
use App\Models\FamilyGoal;
use App\Models\FamilyInvitation;
use App\Models\FundAdjustment;
use App\Models\Payment;
use App\Models\PaymentBatch;
use App\Models\PlatformPlan;
use App\Models\User;
use App\Services\AiActionDrafts;
use App\Support\PlatformPlanCatalog;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\Support\Facades\Mail;
use Laravel\Ai\Ai;
use Laravel\Ai\Gateway\FakeTextGateway;
use Laravel\Ai\Responses\Data\ToolCall;
use Laravel\Pennant\Feature;

it('resumes family setup and previews a member summary without creating ledger entries', function () {
    $family = createBrowserFamily(['trial_started_at' => now(), 'trial_ends_at' => now()->addMonthsNoOverflow(6)]);
    $admin = createBrowserAdmin($family);
    $page = loginBrowserAs($admin);
    $page->resize(390, 844);
    $page->navigate(route('family.onboarding'));
    $page->assertSee('Get your family ready')
        ->keys('button:text-is("Mark family details as reviewed")', 'Enter')
        ->assertSee('1 of 3 essentials ready')
        ->assertVisible('#setup-status-workspace:focus')
        ->keys('button:text-is("Mark contribution rules as reviewed")', 'Enter')
        ->assertSee('2 of 3 essentials ready')
        ->assertVisible('#setup-status-rules:focus');
    $page->click('Preview member view');
    $page->assertSee('Example member view');
    $page->assertSee('Preview only.');
    $page->assertNoJavaScriptErrors();
    $page->keys('[data-slot="dialog-close"]', 'Escape');
    $page->refresh()->assertSee('Get your family ready');
    expect(Payment::count())->toBe(0)->and(Expense::count())->toBe(0);
});

it('defaults to Member and lets an email invitee choose their own password', function () {
    Mail::fake();
    $family = createBrowserFamily();
    $admin = createBrowserAdmin($family);
    $email = 'invited-member@example.test';
    $page = loginBrowserAs($admin);

    $page->resize(390, 844)->navigate(route('family.invitations', ['invite' => 1]))
        ->assertValue('#role', 'member')
        ->assertAttribute('button:text-is("Email")', 'aria-pressed', 'true')
        ->click('button:text-is("WhatsApp")')
        ->assertAttribute('button:text-is("WhatsApp")', 'aria-pressed', 'true')
        ->assertAttribute('button:text-is("Email")', 'aria-pressed', 'false')
        ->select('#role', 'admin')
        ->click('Cancel')
        ->click('Invite Member')
        ->assertValue('#role', 'member')
        ->fill('#email', $email)
        ->click('Send Invitation')
        ->assertSee($email)
        ->assertSee('Pending')
        ->assertNoJavaScriptErrors();

    $invitation = FamilyInvitation::sole();
    expect($invitation->role)->toBe(Role::Member);
    Mail::assertQueued(FamilyInvitationMail::class, 1);

    visit(route('invitations.accept', $invitation->token))->resize(390, 844)
        ->assertValue('#email', $email)
        ->assertVisible('#email[readonly]')
        ->fill('#name', 'New Family Member')
        ->fill('#password', 'member-password-example')
        ->fill('#password_confirmation', 'member-password-example')
        ->click('Join '.$family->name)
        ->assertSee('Verify email')
        ->assertNoJavaScriptErrors();

    $invitee = User::where('email', $email)->sole();
    expect($invitee->membershipForFamily($family)?->role)->toBe(Role::Member)
        ->and($invitation->refresh()->accepted_at)->not->toBeNull();
});

it('shows Family plan trial access and identifies Free as the plan after expiry', function () {
    $this->seed(PlatformPlanSeeder::class);
    $trialEndsAt = now()->addMinute();
    $family = createBrowserFamily([
        'trial_started_at' => $trialEndsAt->copy()->subMonthsNoOverflow(6),
        'trial_ends_at' => $trialEndsAt,
    ]);
    $admin = createBrowserAdmin($family);
    $page = loginBrowserAs($admin);

    $page->navigate(route('subscription.index'))
        ->assertSee('Trial active')
        ->assertSee('Plan after trial')
        ->assertMissing('[data-slot="badge"]:text-is("Free Plan")')
        ->assertDontSee('Your current plan');

    $family->update([
        'platform_plan_id' => PlatformPlan::whereSlug(PlatformPlanCatalog::Family)->sole()->id,
        'subscription_status' => 'active',
    ]);
    $page->refresh()
        ->assertSee('Trial active')
        ->assertVisible('[data-slot="badge"]:text-is("Paid plan")')
        ->assertVisible('button:text-is("Cancel Plan")');

    $family->update(['platform_plan_id' => null, 'subscription_status' => 'free']);
    $this->travelTo($trialEndsAt);
    $page->refresh()
        ->assertSee('Family plan trial ended')
        ->assertVisible('[data-slot="badge"]:text-is("Free Plan")')
        ->assertSee('Your current plan')
        ->assertDontSee('Trial active')
        ->assertNoJavaScriptErrors();
});

it('shows platform-assigned plans without checkout controls for an unpaid family', function () {
    $this->seed(PlatformPlanSeeder::class);
    $family = createBrowserFamily();
    $growth = PlatformPlan::whereSlug(PlatformPlanCatalog::Growth)->sole();
    $family->platformPlanOverride()->associate($growth)->save();

    $page = loginBrowserAs(createBrowserAdmin($family));
    $page->navigate(route('subscription.index'))
        ->assertSee('Admin-assigned plan')
        ->assertSee('Your plan is managed by the platform team.')
        ->assertVisible('[data-slot="badge"]:text-is("Current")')
        ->assertDontSee($growth->formattedPrice())
        ->assertMissing('button:text-is("Subscribe")')
        ->assertMissing('button:text-is("Cancel paid subscription")')
        ->assertNoJavaScriptErrors();
});

it('creates edits traces and archives a visual goal on a narrow screen', function () {
    $family = createBrowserFamily();
    $admin = createBrowserAdmin($family);
    Expense::factory()->recordedBy($admin)->create(['amount' => 250, 'description' => 'Goal source expense', 'spent_at' => today()]);
    $page = loginBrowserAs($admin);
    $page->resize(390, 844)->navigate(route('family.goals.index'))
        ->assertSee('Money stays in the shared fund')
        ->click('New goal')->fill('#goal-name', 'Education reserve target')
        ->fill('#goal-target', '5000')->click('Create visual goal')
        ->assertSee('Education reserve target')->assertNoJavaScriptErrors();
    expect(FamilyGoal::sole()->target_amount)->toBe(5000);
    $page->click('View supporting entries')->assertSee('Goal source expense')->assertSee('Family financial activity');
    $page->navigate(route('family.goals.index'))->click('[aria-label="Edit goal Education reserve target"]')
        ->fill('#goal-name', 'School target')->click('Save changes')->assertSee('School target');
    $page->click('[aria-label="Archive goal School target"]')->assertDontSee('School target')
        ->click('Include archived goals')->assertSee('School target')
        ->click('[aria-label="Restore goal School target"]')->assertSee('School target')->assertNoJavaScriptErrors();
    expect(FamilyGoal::sole()->archived_at)->toBeNull()->and(Payment::count())->toBe(0)->and(Expense::count())->toBe(1);
});

it('records an AI expense draft after human review and reverses it without deleting the audit entry', function () {
    $family = createBrowserFamily();
    $admin = createBrowserAdmin($family);
    $page = loginBrowserAs($admin);
    $draft = app(AiActionDrafts::class)->create($admin, $family, AiActionKind::Expense, ['amount' => 750, 'description' => 'Human reviewed AI draft', 'spent_at' => today()->toDateString()]);
    $page->navigate($draft['review_url'])->assertSee('AI draft')
        ->assertValue('#amount', '750')->assertValue('#description', 'Human reviewed AI draft')
        ->assertNoJavaScriptErrors();
    expect(Expense::count())->toBe(0);
    $page->click('button[type="submit"]')->assertSee('Human reviewed AI draft')->assertNoJavaScriptErrors();
    expect(Expense::count())->toBe(1);
    $page->navigate($draft['review_url'])->click('button[type="submit"]')->assertSee('Human reviewed AI draft');
    expect(Expense::count())->toBe(1);
    $page->resize(390, 844)->click('button:text-is("Reverse")')->assertSee('Reverse expense')
        ->fill('#expense-reversal-reason', 'Synthetic draft verification')
        ->click('button:text-is("Reverse expense")')->assertSee('Synthetic draft verification')
        ->assertNoJavaScriptErrors();
    expect(Expense::sole()->isReversed())->toBeTrue()
        ->and(Expense::query()->effective()->count())->toBe(0);
});

it('keeps a recorded AI adjustment draft idempotent when reopened in the same tab', function () {
    $family = createBrowserFamily();
    $admin = createBrowserAdmin($family);
    $page = loginBrowserAs($admin);
    $draft = app(AiActionDrafts::class)->create($admin, $family, AiActionKind::Adjustment, [
        'amount' => 750, 'description' => 'Reviewed adjustment draft', 'recorded_at' => today()->toDateString(),
    ]);
    $page->navigate($draft['review_url'])->assertSee('AI draft')->assertValue('#amount', '750');
    expect(FundAdjustment::count())->toBe(0);
    $page->click('form button[type="submit"]')->assertSee('Reviewed adjustment draft')->assertDontSee('AI draft');
    expect(FundAdjustment::count())->toBe(1);
    $page->navigate($draft['review_url'])->assertSee('AI draft')
        ->assertDontSee('We could not confirm whether the adjustment was recorded.')
        ->click('form button[type="submit"]')->assertSee('Reviewed adjustment draft')->assertNoJavaScriptErrors();
    expect(FundAdjustment::count())->toBe(1);
    $page->click('Record Adjustment');
    fillBrowserFieldWithoutChange($page, '#amount', '100');
    fillBrowserFieldWithoutChange($page, '#description', 'Separate manual adjustment');
    $page->click('form button[type="submit"]')->assertSee('Separate manual adjustment')->assertNoJavaScriptErrors();
    expect(FundAdjustment::count())->toBe(2);
});

it('opens an AI payment draft at allocation review without posting a receipt', function () {
    $family = createBrowserFamily();
    $admin = createBrowserAdmin($family);
    $member = createBrowserMember($family, ['name' => 'Draft member']);
    $contribution = Contribution::factory()->forUser($member)->currentMonth()->create(['expected_amount' => 4000]);
    $page = loginBrowserAs($admin);
    $draft = app(AiActionDrafts::class)->create($admin, $family, AiActionKind::Payment, [
        'member_id' => $member->id, 'member' => $member->name, 'amount' => 1250,
        'paid_at' => today()->toDateString(), 'notes' => 'Prepared for human review',
        'target_year' => now()->year, 'target_month' => now()->month,
    ]);
    $page->navigate($draft['review_url'])->assertSee('AI draft')
        ->assertValue('#amount', '1250')->assertValue('#notes', 'Prepared for human review')
        ->click('Review payment')->assertSee($contribution->period_label.':')->assertNoJavaScriptErrors();
    expect($page->script('() => document.activeElement?.id'))->toBe('review-heading');
    expect(Payment::count())->toBe(0)->and(PaymentBatch::count())->toBe(0);
});

it('sends a proposed invitation after an explicit approval in chat', function () {
    Mail::fake();
    $family = createBrowserFamily();
    $admin = createBrowserAdmin($family);
    Feature::for($admin)->activate(AiAssistant::class);
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        new ToolCall('browser_invite', 'SendInvitation', [
            'delivery_method' => 'email',
            'email' => 'browser-invite@example.test',
            'role' => 'member',
            'category' => 'employed',
        ]),
        'Invite a family member',
        'Invitation sent.',
    ]));

    $proposal = (new FamilyAssistant($admin))->forParticipant($admin->familyMemberships()->whereBelongsTo($family)->sole())
        ->prompt('Invite browser-invite@example.test.');
    $page = loginBrowserAs($admin);
    $page->resize(390, 844)->navigate(route('ai.index', ['conversation' => $proposal->conversationId]))
        ->assertSee('Review proposed actions')->assertSee('browser-invite@example.test')->assertNoJavaScriptErrors();
    expect(FamilyInvitation::count())->toBe(0);

    expect($page->script(<<<'JS'
        () => {
            const approval = document.querySelector('[aria-label="Review proposed actions"]');
            const submit = approval.querySelector('button');
            const navigationTop = document.querySelector('[aria-label="Mobile navigation"]').getBoundingClientRect().top;
            const choices = [...approval.querySelectorAll('label')];
            const detailsBottom = approval.querySelector('fieldset').parentElement.getBoundingClientRect().bottom;

            return {
                submitDisabled: submit.disabled,
                submitAboveNavigation: submit.getBoundingClientRect().bottom <= navigationTop,
                choicesVisible: choices.length === 2 && choices.every(choice => choice.getBoundingClientRect().bottom <= detailsBottom),
            };
        }
        JS))->toBe(['submitDisabled' => true, 'submitAboveNavigation' => true, 'choicesVisible' => true]);

    $page->keys('input[value="approve"]', 'Space')->assertNoJavaScriptErrors();

    expect($page->script(<<<'JS'
        () => document.querySelector('[aria-label="Review proposed actions"] button').disabled
        JS))->toBeFalse();
    $page->click('Submit decisions')->assertSee('Invitation sent.')
        ->assertMissing('[aria-label="Review proposed actions"]')->assertNoJavaScriptErrors();
    expect(FamilyInvitation::sole()->email)->toBe('browser-invite@example.test');
    Mail::assertQueued(FamilyInvitationMail::class, 1);
});
