<?php

declare(strict_types=1);

namespace App\Services;

use App\Enums\AutopayAmountPolicy;
use App\Models\AutopayMandate;
use Illuminate\Support\Carbon;

final class AutopayChargeCalculator
{
    public function computeAmount(AutopayMandate $mandate, int $monthlyDue, int $totalOutstanding): int
    {
        $max = max(0, $mandate->max_charge_amount);
        $monthly = max(0, $monthlyDue);
        $outstanding = max(0, $totalOutstanding);

        return match ($mandate->amount_policy) {
            AutopayAmountPolicy::MonthlyDue => min($monthly, $max),
            AutopayAmountPolicy::FixedAmount => $outstanding > 0
                ? min(max(0, (int) ($mandate->fixed_amount ?? 0)), $outstanding, $max)
                : 0,
            AutopayAmountPolicy::OutstandingUpToMax => min($outstanding, $max),
        };
    }

    public function nextMonthlyAttemptAt(int $chargeDayOfMonth, ?Carbon $from = null): Carbon
    {
        $base = ($from ?? now('UTC'))->copy()->setTimezone('UTC')->startOfMonth()->addMonthNoOverflow();
        $day = max(1, min($chargeDayOfMonth, $base->daysInMonth));

        return $base->day($day)->setTime(8, 0, 0);
    }
}
