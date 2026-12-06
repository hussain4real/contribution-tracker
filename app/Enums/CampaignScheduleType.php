<?php

declare(strict_types=1);

namespace App\Enums;

enum CampaignScheduleType: string
{
    case OneTime = 'one_time';
    case Installment = 'installment';

    public function label(): string
    {
        return match ($this) {
            self::OneTime => 'One-time',
            self::Installment => 'Installments',
        };
    }
}
