<?php

declare(strict_types=1);

use App\Enums\AutopayAmountPolicy;
use App\Models\AutopayMandate;
use App\Services\AutopayChargeCalculator;
use Illuminate\Support\Carbon;
use Tests\TestCase;

uses(TestCase::class);

it('computes capped autopay charge amounts for all policies and schedules next monthly run', function () {
    $calculator = new AutopayChargeCalculator;

    $monthlyMandate = new AutopayMandate([
        'amount_policy' => AutopayAmountPolicy::MonthlyDue,
        'max_charge_amount' => 8000,
    ]);
    expect($calculator->computeAmount($monthlyMandate, 5000, 15000))->toBe(5000)
        ->and($calculator->computeAmount($monthlyMandate, 12000, 15000))->toBe(8000)
        ->and($calculator->computeAmount($monthlyMandate, 0, 10000))->toBe(0);

    $fixedMandate = new AutopayMandate([
        'amount_policy' => AutopayAmountPolicy::FixedAmount,
        'fixed_amount' => 6000,
        'max_charge_amount' => 10000,
    ]);
    expect($calculator->computeAmount($fixedMandate, 5000, 4000))->toBe(4000)
        ->and($calculator->computeAmount($fixedMandate, 5000, 12000))->toBe(6000)
        ->and($calculator->computeAmount($fixedMandate, 0, 0))->toBe(0);

    $outstandingMandate = new AutopayMandate([
        'amount_policy' => AutopayAmountPolicy::OutstandingUpToMax,
        'max_charge_amount' => 9000,
    ]);
    expect($calculator->computeAmount($outstandingMandate, 3000, 14000))->toBe(9000)
        ->and($calculator->computeAmount($outstandingMandate, 3000, 4500))->toBe(4500);

    $next = $calculator->nextMonthlyAttemptAt(31, Carbon::parse('2026-01-15 10:00:00', 'UTC'));
    expect($next->toDateTimeString())->toBe('2026-02-28 08:00:00');
});
