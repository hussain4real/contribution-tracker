<?php

declare(strict_types=1);

namespace App\Support;

use App\Models\FamilyMembership;
use Illuminate\Support\Carbon;

final class MemberNotificationPreferences
{
    /** @var list<string> */
    public const AllChannels = ['mail', 'whatsapp', 'webpush'];

    /** @var list<string> */
    public const AllTypes = [
        'contribution_due',
        'contribution_follow_up',
        'campaign_due',
        'receipt',
        'proof_update',
        'dispute_update',
        'autopay_notice',
    ];

    /** @var list<string> */
    public const DigestFrequencies = ['immediate', 'daily', 'weekly'];

    /**
     * @param  list<string>  $channels
     * @param  list<string>  $reminderTypes
     * @param  array{enabled: bool, start: string, end: string, timezone: string}  $quietHours
     */
    public function __construct(
        public readonly array $channels,
        public readonly array $reminderTypes,
        public readonly string $digestFrequency,
        public readonly array $quietHours,
    ) {}

    public static function fromMembership(?FamilyMembership $membership): self
    {
        $raw = $membership->notification_preferences ?? [];
        $fallbackChannels = $membership->reminder_channels ?? self::AllChannels;

        $channels = self::filterValues($raw['channels'] ?? $fallbackChannels, self::AllChannels);
        $types = array_key_exists('reminder_types', $raw)
            ? self::filterValues($raw['reminder_types'], self::AllTypes)
            : self::AllTypes;

        $rawDigest = $raw['digest_frequency'] ?? 'immediate';
        $digest = is_string($rawDigest) && in_array($rawDigest, self::DigestFrequencies, true)
            ? $rawDigest
            : 'immediate';

        $rawQuiet = is_array($raw['quiet_hours'] ?? null) ? $raw['quiet_hours'] : [];
        $start = is_string($rawQuiet['start'] ?? null) && preg_match('/^\d{2}:\d{2}$/', $rawQuiet['start']) === 1
            ? $rawQuiet['start']
            : '22:00';
        $end = is_string($rawQuiet['end'] ?? null) && preg_match('/^\d{2}:\d{2}$/', $rawQuiet['end']) === 1
            ? $rawQuiet['end']
            : '07:00';
        $timezone = is_string($rawQuiet['timezone'] ?? null) && in_array($rawQuiet['timezone'], timezone_identifiers_list(), true)
            ? $rawQuiet['timezone']
            : 'UTC';

        return new self(
            channels: $channels,
            reminderTypes: $types,
            digestFrequency: $digest,
            quietHours: [
                'enabled' => (bool) ($rawQuiet['enabled'] ?? false),
                'start' => $start,
                'end' => $end,
                'timezone' => $timezone,
            ],
        );
    }

    /**
     * @return array{
     *     channels: list<string>,
     *     reminder_types: list<string>,
     *     digest_frequency: string,
     *     quiet_hours: array{enabled: bool, start: string, end: string, timezone: string}
     * }
     */
    public function toArray(): array
    {
        return [
            'channels' => $this->channels,
            'reminder_types' => $this->reminderTypes,
            'digest_frequency' => $this->digestFrequency,
            'quiet_hours' => $this->quietHours,
        ];
    }

    public function allowsChannel(string $channel): bool
    {
        return in_array($channel, $this->channels, true);
    }

    public function allowsType(string $type): bool
    {
        return in_array($type, $this->reminderTypes, true);
    }

    public function isWithinQuietHours(?Carbon $now = null): bool
    {
        return $this->nextDeliveryTime($now) !== null;
    }

    public function nextDeliveryTime(?Carbon $now = null): ?Carbon
    {
        if (! $this->quietHours['enabled']) {
            return null;
        }

        [$startHour, $startMinute] = array_map('intval', explode(':', $this->quietHours['start']));
        [$endHour, $endMinute] = array_map('intval', explode(':', $this->quietHours['end']));
        $startTotal = ($startHour * 60) + $startMinute;
        $endTotal = ($endHour * 60) + $endMinute;

        if ($startTotal === $endTotal) {
            return null;
        }

        $local = ($now ?? now('UTC'))->copy()->setTimezone($this->quietHours['timezone']);
        $currentTotal = ($local->hour * 60) + $local->minute;

        if ($startTotal < $endTotal) {
            if ($currentTotal >= $startTotal && $currentTotal < $endTotal) {
                return $local->copy()->setTime($endHour, $endMinute, 0)->setTimezone('UTC');
            }

            return null;
        }

        if ($currentTotal >= $startTotal) {
            return $local->copy()->addDay()->setTime($endHour, $endMinute, 0)->setTimezone('UTC');
        }

        if ($currentTotal < $endTotal) {
            return $local->copy()->setTime($endHour, $endMinute, 0)->setTimezone('UTC');
        }

        return null;
    }

    /**
     * @param  list<string>  $allowed
     * @return list<string>
     */
    private static function filterValues(mixed $input, array $allowed): array
    {
        if (! is_array($input)) {
            return [];
        }

        $items = [];
        foreach ($input as $item) {
            if (is_string($item) && in_array($item, $allowed, true) && ! in_array($item, $items, true)) {
                $items[] = $item;
            }
        }

        return $items;
    }
}
