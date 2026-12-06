<?php

declare(strict_types=1);

use App\Support\MemberNotificationPreferences;
use Illuminate\Support\Carbon;

it('evaluates overnight quiet hours with timezone and calculates next delivery time in UTC', function () {
    $prefs = new MemberNotificationPreferences(
        channels: ['mail', 'whatsapp'],
        reminderTypes: ['contribution_due', 'dispute_update'],
        digestFrequency: 'daily',
        quietHours: [
            'enabled' => true,
            'start' => '22:00',
            'end' => '07:00',
            'timezone' => 'Africa/Lagos', // UTC+1
        ],
    );

    // 21:30 UTC == 22:30 Africa/Lagos (inside quiet hours -> next 07:00 WAT = 06:00 UTC next day)
    $insideLate = Carbon::parse('2026-12-05 21:30:00', 'UTC');
    expect($prefs->isWithinQuietHours($insideLate))->toBeTrue()
        ->and($prefs->nextDeliveryTime($insideLate)?->toDateTimeString())->toBe('2026-12-06 06:00:00');

    // 05:30 UTC == 06:30 Africa/Lagos (inside quiet hours -> same day 07:00 WAT = 06:00 UTC)
    $insideEarly = Carbon::parse('2026-12-06 05:30:00', 'UTC');
    expect($prefs->isWithinQuietHours($insideEarly))->toBeTrue()
        ->and($prefs->nextDeliveryTime($insideEarly)?->toDateTimeString())->toBe('2026-12-06 06:00:00');

    // 10:00 UTC == 11:00 Africa/Lagos (outside quiet hours -> null)
    $outside = Carbon::parse('2026-12-06 10:00:00', 'UTC');
    expect($prefs->isWithinQuietHours($outside))->toBeFalse()
        ->and($prefs->nextDeliveryTime($outside))->toBeNull()
        ->and($prefs->allowsChannel('mail'))->toBeTrue()
        ->and($prefs->allowsChannel('webpush'))->toBeFalse()
        ->and($prefs->allowsType('contribution_due'))->toBeTrue()
        ->and($prefs->allowsType('contribution_follow_up'))->toBeFalse();
});
