<?php

declare(strict_types=1);

namespace App\Enums;

enum AutopayAmountPolicy: string
{
    case MonthlyDue = 'monthly_due';
    case FixedAmount = 'fixed_amount';
    case OutstandingUpToMax = 'outstanding_up_to_max';

    public function label(): string
    {
        return match ($this) {
            self::MonthlyDue => 'Current monthly due',
            self::FixedAmount => 'Fixed recurring amount',
            self::OutstandingUpToMax => 'Total outstanding up to max cap',
        };
    }
}
