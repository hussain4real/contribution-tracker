<?php

declare(strict_types=1);

namespace App\Enums;

enum OfflineMutationType: string
{
    case ManualPayment = 'manual_payment';
    case Expense = 'expense';
    case ExpenseRequest = 'expense_request';
    case FundAdjustment = 'fund_adjustment';

    public function label(): string
    {
        return match ($this) {
            self::ManualPayment => 'Manual Payment',
            self::Expense => 'Expense',
            self::ExpenseRequest => 'Expense Request',
            self::FundAdjustment => 'Fund Adjustment',
        };
    }
}
