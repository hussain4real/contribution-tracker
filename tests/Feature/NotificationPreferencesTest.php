<?php

declare(strict_types=1);

use App\Channels\WhatsAppChannel;
use App\Models\Contribution;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyMembership;
use App\Models\User;
use App\Notifications\ContributionReminderNotification;
use Inertia\Testing\AssertableInertia as Assert;
use NotificationChannels\WebPush\WebPushChannel;

it('saves expanded member notification preferences and honors reminder type opt-outs', function () {
    $family = Family::factory()->create();
    $category = FamilyCategory::factory()->create(['family_id' => $family->id, 'monthly_amount' => 5000]);
    $member = User::factory()->member()->create([
        'family_id' => $family->id,
        'family_category_id' => $category->id,
    ]);

    $this->actingAs($member)
        ->put(route('notifications.reminder-preferences', ['current_family' => $family->slug]), [
            'channels' => ['mail', 'webpush'],
            'reminder_types' => ['contribution_due', 'dispute_update'],
            'digest_frequency' => 'daily',
            'quiet_hours_enabled' => true,
            'quiet_hours_start' => '21:30',
            'quiet_hours_end' => '06:30',
            'timezone' => 'Africa/Lagos',
        ])
        ->assertRedirect();

    $membership = FamilyMembership::query()
        ->where('family_id', $family->id)
        ->where('user_id', $member->id)
        ->firstOrFail();

    expect($membership->reminder_channels)->toBe(['mail', 'webpush'])
        ->and($membership->notification_preferences)->toMatchArray([
            'channels' => ['mail', 'webpush'],
            'reminder_types' => ['contribution_due', 'dispute_update'],
            'digest_frequency' => 'daily',
            'quiet_hours' => [
                'enabled' => true,
                'start' => '21:30',
                'end' => '06:30',
                'timezone' => 'Africa/Lagos',
            ],
        ]);

    $this->actingAs($member)
        ->get(route('notifications.index', ['current_family' => $family->slug]))
        ->assertOk()
        ->assertInertia(fn (Assert $page) => $page
            ->component('Notifications/Index')
            ->where('notificationPreferences.digest_frequency', 'daily')
            ->where('notificationPreferences.quiet_hours.enabled', true)
        );

    $contribution = Contribution::factory()->create([
        'family_id' => $family->id,
        'user_id' => $member->id,
        'family_category_id' => $category->id,
        'year' => 2026,
        'month' => 12,
        'expected_amount' => 5000,
    ]);

    $dueNotification = new ContributionReminderNotification($contribution, 'reminder');
    $followUpNotification = new ContributionReminderNotification($contribution, 'follow_up');

    expect($dueNotification->via($member))
        ->toContain('mail', WebPushChannel::class)
        ->not->toContain(WhatsAppChannel::class);

    // Follow-up was opted out in reminder_types, so only internal database channel remains
    expect($followUpNotification->via($member))->toBe(['database']);
});
