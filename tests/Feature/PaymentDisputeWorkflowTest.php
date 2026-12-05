<?php

declare(strict_types=1);

use App\Enums\DisputeStatus;
use App\Models\AuditEvent;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\PaymentDispute;
use App\Models\User;
use Inertia\Testing\AssertableInertia as Assert;

it('restricts disputes to a member’s own records and supports private officer correspondence and resolution', function () {
    $family = Family::factory()->create();
    $category = FamilyCategory::factory()->create(['family_id' => $family->id, 'monthly_amount' => 5000]);

    $admin = User::factory()->admin()->create(['family_id' => $family->id, 'name' => 'Admin']);
    $memberOne = User::factory()->member()->create(['family_id' => $family->id, 'family_category_id' => $category->id, 'name' => 'Amina']);
    $memberTwo = User::factory()->member()->create(['family_id' => $family->id, 'family_category_id' => $category->id, 'name' => 'Bala']);

    $contribOne = Contribution::factory()->create([
        'family_id' => $family->id,
        'user_id' => $memberOne->id,
        'family_category_id' => $category->id,
        'year' => 2026,
        'month' => 11,
        'expected_amount' => 5000,
    ]);
    $contribTwo = Contribution::factory()->create([
        'family_id' => $family->id,
        'user_id' => $memberTwo->id,
        'family_category_id' => $category->id,
        'year' => 2026,
        'month' => 11,
        'expected_amount' => 5000,
    ]);

    // Member One cannot open a dispute against Member Two's contribution
    $this->actingAs($memberOne)
        ->post(route('disputes.store', ['current_family' => $family->slug]), [
            'disputable_type' => 'contribution',
            'disputable_id' => $contribTwo->id,
            'subject' => 'Not my record',
            'description' => 'Testing ownership check.',
        ])
        ->assertForbidden();

    // Member One opens a dispute against their own contribution
    $this->actingAs($memberOne)
        ->post(route('disputes.store', ['current_family' => $family->slug]), [
            'disputable_type' => 'contribution',
            'disputable_id' => $contribOne->id,
            'subject' => 'Duplicate debit notice',
            'description' => 'Bank statement shows I already settled November.',
        ])
        ->assertRedirect();

    $dispute = PaymentDispute::query()->where('family_id', $family->id)->firstOrFail();
    expect($dispute->status)->toBe(DisputeStatus::Open);

    // Member Two cannot view or reply to Member One's private dispute
    $this->actingAs($memberTwo)
        ->get(route('disputes.show', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]))
        ->assertForbidden();

    $this->actingAs($memberTwo)
        ->post(route('disputes.messages.store', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]), [
            'body' => 'Snooping message',
        ])
        ->assertForbidden();

    // Officer replies -> transitions to Responded
    $this->actingAs($admin)
        ->post(route('disputes.messages.store', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]), [
            'body' => 'Checking transfer reference now.',
        ])
        ->assertRedirect();

    expect($dispute->refresh()->status)->toBe(DisputeStatus::Responded);

    // Member replies -> stays Responded
    $this->actingAs($memberOne)
        ->post(route('disputes.messages.store', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]), [
            'body' => 'Reference is NIP-5511.',
        ])
        ->assertRedirect();

    // Member cannot resolve their own dispute
    $this->actingAs($memberOne)
        ->post(route('disputes.resolve', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]), [
            'resolution_note' => 'Self-approved',
        ])
        ->assertForbidden();

    // Officer resolves dispute; thread becomes closed to further replies
    $this->actingAs($admin)
        ->post(route('disputes.resolve', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]), [
            'resolution_note' => 'Verified transfer NIP-5511 and posted receipt.',
        ])
        ->assertRedirect();

    expect($dispute->refresh()->status)->toBe(DisputeStatus::Resolved)
        ->and($dispute->resolution_note)->toBe('Verified transfer NIP-5511 and posted receipt.')
        ->and(AuditEvent::query()->where('action', 'payment_dispute.resolved')->count())->toBe(1);

    $this->actingAs($memberOne)
        ->post(route('disputes.messages.store', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]), [
            'body' => 'Reply after resolution',
        ])
        ->assertForbidden();

    $this->actingAs($memberOne)
        ->get(route('disputes.show', ['current_family' => $family->slug, 'payment_dispute' => $dispute->id]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Disputes/Show')
            ->has('messages', 2)
            ->where('dispute.status', DisputeStatus::Resolved->value)
            ->where('can.reply', false)
        );
});
