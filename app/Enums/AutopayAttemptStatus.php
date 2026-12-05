<?php

declare(strict_types=1);

namespace App\Enums;

enum AutopayAttemptStatus: string
{
    case Queued = 'queued';
    case Processing = 'processing';
    case ChallengeRequired = 'challenge_required';
    case Succeeded = 'succeeded';
    case Failed = 'failed';

    public function label(): string
    {
        return match ($this) {
            self::Queued => 'Queued',
            self::Processing => 'Processing',
            self::ChallengeRequired => 'Verification Required',
            self::Succeeded => 'Succeeded',
            self::Failed => 'Failed',
        };
    }
}
