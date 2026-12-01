<?php

declare(strict_types=1);

use App\Actions\ReversePaymentBatch;
use App\Enums\Role;
use App\Mail\FamilyInvitationMail;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyInvitation;
use App\Models\Payment;
use App\Models\PaymentBatch;
use App\Models\User;
use App\Services\FamilyOnboarding;
use App\Services\PaymentAllocationService;
use Illuminate\Support\Facades\Auth;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Facades\URL;
use Inertia\Testing\AssertableInertia as Assert;

it('takes a new family from registration through an accepted invitation without posting money', function () {
    Mail::fake();
    $this->post(route('register.store'), [
        'family_name' => 'Onboarding test family',
        'name' => 'Onboarding owner',
        'email' => 'owner@example.test',
        'password' => 'password',
        'password_confirmation' => 'password',
    ])->assertRedirect()->assertSessionHasNoErrors();

    $owner = User::sole();
    $family = Family::sole();
    $verifyOwner = URL::temporarySignedRoute('verification.verify', now()->addHour(), [
        'id' => $owner->id, 'hash' => sha1($owner->email),
    ]);
    $this->get($verifyOwner)->assertRedirect();
    $setupUrl = route('family.onboarding', ['current_family' => $family->slug]);
    $this->get($setupUrl)->assertInertia(fn (Assert $page) => $page
        ->where('guide.completed', 0)->where('guide.next.title', 'Review family details'));
    foreach (['workspace', 'rules'] as $step) {
        $this->patch(route('family.onboarding.review', ['current_family' => $family->slug]), ['step' => $step])
            ->assertRedirect($setupUrl)->assertSessionHasNoErrors();
    }
    $this->get($setupUrl)->assertInertia(fn (Assert $page) => $page->where('guide.completed', 2));

    $this->post(route('family.invitations.store', ['current_family' => $family->slug]), [
        'email' => 'member@example.test',
        'role' => Role::Member->value,
        'family_category_id' => $family->categories()->where('slug', 'employed')->sole()->id,
    ])->assertRedirect()->assertSessionHasNoErrors();
    $invitation = FamilyInvitation::sole();
    $acceptUrl = route('invitations.accept', $invitation->token);
    Mail::assertQueued(FamilyInvitationMail::class, fn (FamilyInvitationMail $mail) => $mail->hasTo('member@example.test') && $mail->acceptUrl === $acceptUrl);
    $this->get($setupUrl)->assertInertia(fn (Assert $page) => $page->where('guide.completed', 3));

    Auth::logout();
    $this->get($acceptUrl)->assertInertia(fn (Assert $page) => $page
        ->component('auth/AcceptInvitation')->where('invitation.family_name', $family->name));
    $this->post(route('register.store'), [
        'name' => 'Onboarding member',
        'email' => 'member@example.test',
        'password' => 'password',
        'password_confirmation' => 'password',
        'invitation_token' => $invitation->token,
    ])->assertRedirect()->assertSessionHasNoErrors();

    $member = User::where('email', 'member@example.test')->sole();
    expect($member->membershipForFamily($family)?->role)->toBe(Role::Member)
        ->and($invitation->refresh()->accepted_at)->not->toBeNull()
        ->and(PaymentBatch::count())->toBe(0)
        ->and(Payment::count())->toBe(0);
    $verifyMember = URL::temporarySignedRoute('verification.verify', now()->addHour(), [
        'id' => $member->id, 'hash' => sha1($member->email),
    ]);
    $this->get($verifyMember)->assertRedirect();
    $this->get(route('contributions.my', ['current_family' => $family->slug]))
        ->assertInertia(fn (Assert $page) => $page->component('Contributions/My'));
    $this->get($setupUrl)->assertForbidden();
    $this->actingAs($owner->refresh())->get($setupUrl)->assertInertia(fn (Assert $page) => $page
        ->where('guide.completed', 3)->where('guide.steps.3.completed', false));
});

it('shows resumable family setup without inserting example members or money', function () {
    $family = Family::factory()->create(['bank_name' => null, 'account_name' => null, 'account_number' => null]);
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    $before = [User::count(), Contribution::count(), Payment::count(), PaymentBatch::count()];
    $this->actingAs($admin)->get(route('family.onboarding'))->assertOk()->assertInertia(fn (Assert $page) => $page
        ->component('Family/Onboarding')->where('guide.total', 3)->has('guide.steps', 6)
        ->where('guide.steps.0.completed', true)->where('guide.steps.2.completed', false)
        ->where('guide.steps.3.completed', false)->where('guide.steps.4.optional', true));
    expect([User::count(), Contribution::count(), Payment::count(), PaymentBatch::count()])->toBe($before);
    $this->get(route('dashboard'))->assertInertia(fn (Assert $page) => $page->has('onboarding')->where('onboarding.total', 3));
});

it('requires a contribution category before marking contribution rules as reviewed', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->nonPaying()->create(['family_id' => $family->id]);

    $this->actingAs($admin)->patch(route('family.onboarding.review'), ['step' => 'rules'])
        ->assertSessionHasErrors(['step' => 'Add a contribution category before marking the rules as reviewed.']);

    expect($family->refresh()->contribution_rules_reviewed_at)->toBeNull();
});

it('derives current progress from this family including invitations and optional settings', function () {
    $family = Family::factory()->create(['bank_name' => 'Example Bank', 'bank_code' => '011', 'account_name' => 'Family', 'account_number' => '1234567890', 'reminder_settings' => Family::DEFAULT_REMINDER_SETTINGS]);
    $admin = User::factory()->admin()->create(['family_id' => $family->id]);
    FamilyCategory::factory()->create(['family_id' => $family->id]);
    FamilyInvitation::factory()->create(['family_id' => $family->id, 'invited_by' => $admin->id, 'expires_at' => now()->addDay()]);
    $guide = app(FamilyOnboarding::class)->forFamily($family);
    expect($guide['completed'])->toBe(3)->and($guide['steps'][1]['completed'])->toBeTrue()
        ->and($guide['steps'][2]['completed'])->toBeTrue()->and($guide['steps'][4]['completed'])->toBeTrue()
        ->and($guide['steps'][5]['completed'])->toBeTrue();
    FamilyInvitation::query()->where('family_id', $family->id)->update(['expires_at' => now()->subDay()]);
    expect(app(FamilyOnboarding::class)->forFamily($family)['steps'][2]['completed'])->toBeFalse();
    User::factory()->member()->create(['family_id' => $family->id]);
    expect(app(FamilyOnboarding::class)->forFamily($family)['steps'][2]['completed'])->toBeTrue();
});

it('counts effective collections and ignores another family and reversed receipts', function () {
    $family = Family::factory()->create();
    $admin = User::factory()->admin()->employed()->create(['family_id' => $family->id]);
    Contribution::factory()->forUser($admin)->currentMonth()->create(['expected_amount' => 4000]);
    $batch = app(PaymentAllocationService::class)->createBatch(member: $admin, amount: 1000, paidAt: now(), recordedBy: $admin, family: $family);
    expect(app(FamilyOnboarding::class)->forFamily($family)['steps'][3]['completed'])->toBeTrue();
    app(ReversePaymentBatch::class)->handle($batch, $admin, 'Synthetic reversal');
    expect(app(FamilyOnboarding::class)->forFamily($family)['steps'][3]['completed'])->toBeFalse();
    $other = Family::factory()->create();
    FamilyInvitation::factory()->create(['family_id' => $other->id]);
    expect(app(FamilyOnboarding::class)->forFamily($family)['steps'][2]['completed'])->toBeFalse();
});

it('restricts setup to an active admin in the selected family', function () {
    $family = Family::factory()->create();
    $member = User::factory()->member()->create(['family_id' => $family->id]);
    $this->actingAs($member)->get(route('family.onboarding'))->assertForbidden();
    $this->get(route('dashboard'))->assertInertia(fn (Assert $page) => $page->missing('onboarding'));
    $admin = User::factory()->admin()->create();
    $this->actingAs($admin)->get(route('family.onboarding', ['current_family' => $family->slug]))->assertForbidden();
});

it('returns an existing account to its invitation after sign-in', function () {
    $family = Family::factory()->create();
    $owner = User::factory()->admin()->create(['family_id' => $family->id]);
    $category = FamilyCategory::factory()->create(['family_id' => $family->id]);
    $invitee = User::factory()->withoutTwoFactor()->create();
    $invitation = FamilyInvitation::factory()->create([
        'family_id' => $family->id,
        'family_category_id' => $category->id,
        'email' => $invitee->email,
        'invited_by' => $owner->id,
        'role' => Role::Member,
    ]);
    $url = route('invitations.accept', $invitation->token);

    $this->get($url)->assertOk();
    $this->post(route('login.store'), ['email' => $invitee->email, 'password' => 'password'])
        ->assertRedirect($url);
    $this->get($url)->assertRedirect(route('dashboard', ['current_family' => $family->slug]));

    expect($invitee->membershipForFamily($family)?->role)->toBe(Role::Member)
        ->and($invitation->refresh()->accepted_at)->not->toBeNull();
});
